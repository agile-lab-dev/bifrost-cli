package harness

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/maximhq/bifrost/cli/internal/config"
)

// copilotProvider names the provider Bifrost owns; its models are selected as "bifrost/<id>".
const copilotProvider = "bifrost"

// CopilotEntry is what Bifrost owns in providers.json: its provider and that provider's models.
type CopilotEntry struct {
	Provider json.RawMessage   `json:"provider,omitempty"`
	Models   []json.RawMessage `json:"models,omitempty"`
}

// copilotObject is a JSON object file whose unrelated values stay raw.
type copilotObject struct {
	path    string
	existed bool
	values  map[string]json.RawMessage
}

// CopilotProviders is Copilot's providers.json.
type CopilotProviders struct {
	copilotObject
	providers, models []json.RawMessage
}

// CopilotSettings is Copilot's settings.json.
type CopilotSettings struct{ copilotObject }

func readCopilotObject(path string) (copilotObject, error) {
	file := copilotObject{path: path, values: map[string]json.RawMessage{}}
	body, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return file, nil
	}
	if err != nil {
		return file, err
	}
	file.existed = true
	if body = normalizeJSONC(body); len(bytes.TrimSpace(body)) == 0 {
		return file, nil
	}
	if err := json.Unmarshal(body, &file.values); err != nil {
		return file, fmt.Errorf("parse %s: %w", path, err)
	}
	if file.values == nil {
		return file, fmt.Errorf("%s must contain a JSON object", path)
	}
	return file, nil
}

// write saves the object owner-only.
func (f *copilotObject) write() error {
	body, err := encodeJSON(f.values, "  ")
	if err != nil {
		return fmt.Errorf("encode %s: %w", f.path, err)
	}
	return writeThroughLink(f.path, body, 0o600)
}

// Existed reports whether the file was there when read.
func (f *copilotObject) Existed() bool { return f.existed }

// ReadCopilotProviders parses providers.json. A missing file is empty.
func ReadCopilotProviders(path string) (*CopilotProviders, error) {
	object, err := readCopilotObject(path)
	if err != nil {
		return nil, err
	}
	file := &CopilotProviders{copilotObject: object}
	for key, list := range map[string]*[]json.RawMessage{"providers": &file.providers, "models": &file.models} {
		value, ok := object.values[key]
		if !ok {
			continue
		}
		if !bytes.HasPrefix(value, []byte("[")) || json.Unmarshal(value, list) != nil {
			return nil, fmt.Errorf("parse %s: %q must be an array", path, key)
		}
	}
	return file, nil
}

func isCopilotProvider(provider json.RawMessage) bool {
	var id struct{ Name string }
	return json.Unmarshal(provider, &id) == nil && id.Name == copilotProvider
}

func isCopilotModel(model json.RawMessage) bool {
	var id struct{ Provider string }
	return json.Unmarshal(model, &id) == nil && id.Provider == copilotProvider
}

// Entry returns the Bifrost provider and its models.
func (f *CopilotProviders) Entry() CopilotEntry {
	var entry CopilotEntry
	if i := slices.IndexFunc(f.providers, isCopilotProvider); i >= 0 {
		entry.Provider = f.providers[i]
	}
	for _, model := range f.models {
		if isCopilotModel(model) {
			entry.Models = append(entry.Models, model)
		}
	}
	return entry
}

// set replaces the Bifrost provider in place, or removes it, and replaces its models.
func (f *CopilotProviders) set(entry CopilotEntry) {
	i := slices.IndexFunc(f.providers, isCopilotProvider)
	switch {
	case i < 0 && entry.Provider != nil:
		f.providers = append(f.providers, entry.Provider)
	case i >= 0 && entry.Provider == nil:
		f.providers = slices.Delete(f.providers, i, i+1)
	case i >= 0:
		f.providers[i] = entry.Provider
	}
	f.models = append(slices.DeleteFunc(f.models, isCopilotModel), entry.Models...)
	for key, list := range map[string][]json.RawMessage{"providers": f.providers, "models": f.models} {
		if len(list) == 0 {
			delete(f.values, key)
			continue
		}
		f.values[key], _ = json.Marshal(list) // raw values that were just parsed
	}
}

// Write stores entry. An unchanged one keeps the file's bytes, made owner-only.
// A file Bifrost created is deleted once nothing is left in it.
func (f *CopilotProviders) Write(entry CopilotEntry, created bool) error {
	before, err := f.Entry().Digest()
	if err != nil {
		return err
	}
	after, err := entry.Digest()
	if err != nil {
		return err
	}
	if before == after {
		return chmodIfPresent(f.path)
	}
	f.set(entry)
	if created && len(f.values) == 0 {
		return removeIfPresent(f.path)
	}
	return f.write()
}

// Digest fingerprints the entry, ignoring key order and layout. An empty entry has none.
func (e CopilotEntry) Digest() (string, error) {
	if e.Provider == nil && len(e.Models) == 0 {
		return "", nil
	}
	body, err := json.Marshal(e)
	if err != nil {
		return "", err
	}
	var value any
	if err := json.Unmarshal(body, &value); err != nil {
		return "", err
	}
	return canonicalDigest(value)
}

// edit changes the entry's provider.
func (e *CopilotEntry) edit(change func(map[string]any) error) error {
	provider := map[string]any{}
	if err := json.Unmarshal(e.Provider, &provider); err != nil {
		return fmt.Errorf("parse the Bifrost provider: %w", err)
	}
	if err := change(provider); err != nil {
		return err
	}
	var err error
	e.Provider, err = json.Marshal(provider)
	return err
}

// SetProject replaces the provider's project header. A zero project changes nothing.
func (e *CopilotEntry) SetProject(project config.Project) error {
	if project == (config.Project{}) {
		return nil
	}
	if err := project.Validate(); err != nil {
		return err
	}
	name, value := project.Header()
	return e.edit(func(provider map[string]any) error {
		headers, err := nativeObject(provider, "headers")
		if err != nil {
			return err
		}
		replaceProjectHeader(headers, name, value)
		return nil
	})
}

// NewEntry builds the Bifrost entry for models, keeping the headers of a current
// provider on the same gateway. Unless complete, the current models are kept too. An empty
// apiKey writes none.
func (f *CopilotProviders) NewEntry(baseURL, apiKey string, models []Model, complete bool) (CopilotEntry, error) {
	current := f.Entry()
	var kept struct {
		BaseURL string            `json:"baseUrl"`
		Headers map[string]string `json:"headers"`
	}
	if current.Provider != nil {
		if err := json.Unmarshal(current.Provider, &kept); err != nil {
			return CopilotEntry{}, fmt.Errorf("parse the Bifrost provider in %s: %w", f.path, err)
		}
	}
	// Another gateway must not receive this one's project or custom headers.
	if kept.BaseURL != openAIBaseURL(baseURL) {
		kept.Headers = nil
	}
	for name := range kept.Headers {
		if isAuthHeader(name) {
			delete(kept.Headers, name)
		}
	}
	provider := map[string]any{"name": copilotProvider, "type": "openai", "baseUrl": openAIBaseURL(baseURL)}
	if apiKey != "" {
		provider["apiKey"] = apiKey
	}
	if len(kept.Headers) > 0 {
		provider["headers"] = kept.Headers
	}
	var entry CopilotEntry
	var err error
	if entry.Provider, err = json.Marshal(provider); err != nil {
		return entry, err
	}
	if !complete {
		entry.Models = current.Models
	}
	seen := map[string]bool{}
	for _, raw := range entry.Models {
		var kept struct{ ID string }
		_ = json.Unmarshal(raw, &kept)
		seen[kept.ID] = true
	}
	for _, model := range models {
		if seen[model.ID] {
			continue
		}
		seen[model.ID] = true
		item := map[string]any{
			"id": model.ID, "provider": copilotProvider,
			"capabilities": map[string]any{"supports": map[string]any{"vision": true, "tool_calls": true}},
		}
		if model.ContextWindow > 0 {
			item["maxPromptTokens"] = model.ContextWindow
		}
		if model.MaxOutput > 0 {
			item["maxOutputTokens"] = model.MaxOutput
		}
		raw, err := json.Marshal(item)
		if err != nil {
			return entry, err
		}
		entry.Models = append(entry.Models, raw)
	}
	return entry, nil
}

// ReadCopilotSettings parses settings.json. A missing file is empty.
func ReadCopilotSettings(path string) (*CopilotSettings, error) {
	object, err := readCopilotObject(path)
	return &CopilotSettings{object}, err
}

// Model returns the raw "model" value, or nil.
func (s *CopilotSettings) Model() json.RawMessage { return s.values["model"] }

// bifrostModel returns the gateway ID of the saved model, or "".
func (s *CopilotSettings) bifrostModel() string {
	var saved string
	_ = json.Unmarshal(s.Model(), &saved)
	id, ok := strings.CutPrefix(saved, copilotProvider+"/")
	if !ok {
		return ""
	}
	return id
}

// UsesBifrost reports whether the saved model is a gateway model.
func (s *CopilotSettings) UsesBifrost() bool { return s.bifrostModel() != "" }

// copilotModelID accepts a gateway ID, or the "bifrost/<id>" Copilot shows.
func copilotModelID(model string) string {
	return strings.TrimPrefix(strings.TrimSpace(model), copilotProvider+"/")
}

// SelectModel returns requested, or the saved gateway model. Without one Copilot
// could use a GitHub model and bypass the gateway.
func (s *CopilotSettings) SelectModel(requested string) (string, error) {
	if requested = copilotModelID(requested); requested != "" {
		return requested, nil
	}
	if saved := s.bifrostModel(); saved != "" {
		return saved, nil
	}
	return "", fmt.Errorf("Copilot CLI requires a model; pass --model provider/model") //nolint:staticcheck // ST1005: Copilot is a product name
}

// UseModel returns the "model" value that selects the gateway model id.
func (s *CopilotSettings) UseModel(id string) json.RawMessage {
	value, _ := json.Marshal(bifrostModelRef(id)) // a string always encodes
	return value
}

// Write stores the raw "model" value, nil removing it. An unchanged one keeps
// the file's bytes, made owner-only. A file Bifrost created is deleted once
// nothing is left in it.
func (s *CopilotSettings) Write(model json.RawMessage, created bool) error {
	if sameJSON(s.Model(), model) {
		return chmodIfPresent(s.path)
	}
	if model == nil {
		delete(s.values, "model")
	} else {
		s.values["model"] = model
	}
	if created && len(s.values) == 0 {
		return removeIfPresent(s.path)
	}
	return s.write()
}

func chmodIfPresent(path string) error {
	if err := os.Chmod(path, 0o600); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func removeIfPresent(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// copilotPaths returns providers.json and settings.json.
func copilotPaths(home string) ([]string, error) {
	dir := strings.TrimSpace(os.Getenv("COPILOT_HOME"))
	if dir == "" {
		dir = filepath.Join(home, ".copilot")
	}
	providers := strings.TrimSpace(os.Getenv("COPILOT_PROVIDERS_CONFIG"))
	if providers == "" {
		providers = filepath.Join(dir, "providers.json")
	}
	paths := []string{providers, filepath.Join(dir, "settings.json")}
	for i := range paths {
		absolute, err := filepath.Abs(paths[i])
		if err != nil {
			return nil, err
		}
		paths[i] = absolute
	}
	return paths, nil
}

// copilotPreLaunch gives the session a temporary providers file, leaving the
// user's Copilot home in place.
func copilotPreLaunch(baseURL, apiKey, model string, models ModelLookup) ([]string, func(), error) {
	paths, err := NativeConfigPaths("copilot")
	if err != nil {
		return nil, nil, err
	}
	file, err := ReadCopilotProviders(paths[0])
	if err != nil {
		return nil, nil, err
	}
	settings, err := ReadCopilotSettings(paths[1])
	if err != nil {
		return nil, nil, err
	}
	if model, err = settings.SelectModel(model); err != nil {
		return nil, nil, err
	}
	listed, complete := models.Find(model)
	entry, err := file.NewEntry(baseURL, apiKey, listed, complete)
	if err != nil {
		return nil, nil, err
	}
	dir, err := os.MkdirTemp("", "bifrost-copilot-*")
	if err != nil {
		return nil, nil, fmt.Errorf("create temporary Copilot providers: %w", err)
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	file.path = filepath.Join(dir, "providers.json")
	file.set(entry)
	if err := file.write(); err != nil {
		cleanup()
		return nil, nil, err
	}
	// COPILOT_MODEL outranks settings.json, so an inherited one must be replaced.
	return []string{"COPILOT_PROVIDERS_CONFIG=" + file.path, "COPILOT_MODEL=" + bifrostModelRef(model)}, cleanup, nil
}

// editCopilotProvider changes the Bifrost provider of the providers file at path.
func editCopilotProvider(path string, edit func(*CopilotEntry) error) error {
	file, err := ReadCopilotProviders(path)
	if err != nil {
		return err
	}
	entry := file.Entry()
	if err := edit(&entry); err != nil {
		return fmt.Errorf("edit %s: %w", path, err)
	}
	file.set(entry)
	return file.write()
}

// SetCopilotTokenHelper makes the provider at path run command for its
// credential before each request.
func SetCopilotTokenHelper(path, command string) error {
	return editCopilotProvider(path, func(entry *CopilotEntry) error {
		return entry.edit(func(provider map[string]any) error {
			provider["apiKeyCommand"] = command
			return nil
		})
	})
}
