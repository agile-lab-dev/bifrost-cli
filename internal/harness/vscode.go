package harness

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"github.com/maximhq/bifrost/cli/internal/config"
)

// VS Code identifies a provider by vendor and name.
const (
	vscodeName   = "Bifrost"
	vscodeVendor = "customendpoint"
)

// vscodeUserKeys are the parts of the provider that VS Code and the user own.
var vscodeUserKeys = []string{"apiKey", "settings"}

// VSCodeModel is one model of the Bifrost provider in VS Code.
type VSCodeModel struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	URL             string `json:"url"`
	ToolCalling     bool   `json:"toolCalling"`
	Vision          bool   `json:"vision"`
	MaxInputTokens  int    `json:"maxInputTokens"`
	MaxOutputTokens int    `json:"maxOutputTokens"`
	// SupportsReasoningEffort lists the levels VS Code's model picker offers.
	SupportsReasoningEffort []string `json:"supportsReasoningEffort"`
}

// VSCodeFile is VS Code's chatLanguageModels.json. Bifrost owns one provider in
// it; the others stay raw JSON.
type VSCodeFile struct {
	path      string
	providers []json.RawMessage
	index     int // the Bifrost provider, or -1
}

// ReadVSCodeFile parses the file. A missing file has no providers.
func ReadVSCodeFile(path string) (*VSCodeFile, error) {
	body, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	file := &VSCodeFile{path: path, providers: []json.RawMessage{}, index: -1}
	if body = normalizeJSONC(body); len(bytes.TrimSpace(body)) == 0 {
		return file, nil
	}
	if err := json.Unmarshal(body, &file.providers); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	file.index = slices.IndexFunc(file.providers, func(provider json.RawMessage) bool {
		var id struct{ Name, Vendor string }
		return json.Unmarshal(provider, &id) == nil && id.Name == vscodeName && id.Vendor == vscodeVendor
	})
	return file, nil
}

// Entry returns the Bifrost provider, or nil.
func (f *VSCodeFile) Entry() json.RawMessage {
	if f.index < 0 {
		return nil
	}
	return f.providers[f.index]
}

// Write replaces, appends or (nil) removes the Bifrost provider and saves the
// file, through a symlink and keeping its mode. Comments are lost. An unchanged
// provider leaves the file untouched.
func (f *VSCodeFile) Write(entry json.RawMessage) error {
	switch {
	case sameJSON(f.Entry(), entry):
		return nil
	case entry == nil:
		f.providers = slices.Delete(f.providers, f.index, f.index+1)
		f.index = -1
	case f.index < 0:
		f.index = len(f.providers)
		f.providers = append(f.providers, entry)
	default:
		f.providers[f.index] = entry
	}
	body, err := encodeJSON(f.providers, "\t")
	if err != nil {
		return fmt.Errorf("encode %s: %w", f.path, err)
	}
	mode := os.FileMode(0o600)
	if info, err := os.Stat(f.path); err == nil {
		mode = info.Mode().Perm()
	}
	return writeThroughLink(f.path, body, mode)
}

// encodeJSON indents value and leaves HTML characters alone.
func encodeJSON(value any, indent string) ([]byte, error) {
	var body bytes.Buffer
	encoder := json.NewEncoder(&body)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", indent)
	err := encoder.Encode(value)
	return body.Bytes(), err
}

// writeThroughLink writes path atomically, through a symlink.
func writeThroughLink(path string, body []byte, mode os.FileMode) error {
	if target, err := filepath.EvalSymlinks(path); err == nil {
		path = target
	} else if info, statErr := os.Lstat(path); statErr == nil && info.Mode()&os.ModeSymlink != 0 {
		// Renaming over a dangling link would destroy it.
		return fmt.Errorf("resolve symlink %s: %w", path, err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create directory of %s: %w", path, err)
	}
	return config.WriteAtomic(path, body, mode)
}

// NewVSCodeEntry builds the Bifrost provider, keeping the apiKey and settings of
// current. Without a key it references a new VS Code secret and reports that.
func NewVSCodeEntry(current json.RawMessage, models []VSCodeModel) (entry json.RawMessage, newSecret bool, err error) {
	var kept struct {
		APIKey   string          `json:"apiKey"`
		Settings json.RawMessage `json:"settings"`
	}
	if current != nil {
		if err := json.Unmarshal(current, &kept); err != nil {
			return nil, false, fmt.Errorf("parse the VS Code Bifrost entry: %w", err)
		}
	}
	if newSecret = kept.APIKey == ""; newSecret {
		id := make([]byte, 4)
		if _, err := rand.Read(id); err != nil {
			return nil, false, fmt.Errorf("generate a secret reference: %w", err)
		}
		kept.APIKey = fmt.Sprintf("${input:chat.lm.secret.%x}", id)
	}
	entry, err = json.Marshal(struct { //nolint:gosec // apiKey is a VS Code secret reference, not the secret
		Name     string          `json:"name"`
		Vendor   string          `json:"vendor"`
		APIKey   string          `json:"apiKey"`
		APIType  string          `json:"apiType"`
		Models   []VSCodeModel   `json:"models"`
		Settings json.RawMessage `json:"settings,omitempty"`
	}{vscodeName, vscodeVendor, kept.APIKey, "chat-completions", models, kept.Settings})
	return entry, newSecret, err
}

// RestoredVSCodeEntry returns original with the apiKey and settings of current:
// VS Code replaces the key reference, and settings are the user's choices.
func RestoredVSCodeEntry(original, current json.RawMessage) (json.RawMessage, error) {
	if current == nil {
		return original, nil
	}
	var restored, now map[string]json.RawMessage
	if err := json.Unmarshal(original, &restored); err != nil {
		return nil, fmt.Errorf("parse the original VS Code entry: %w", err)
	}
	if err := json.Unmarshal(current, &now); err != nil {
		return nil, fmt.Errorf("parse the VS Code Bifrost entry: %w", err)
	}
	for _, key := range vscodeUserKeys {
		if value, ok := now[key]; ok {
			restored[key] = value
		} else {
			delete(restored, key)
		}
	}
	return json.Marshal(restored)
}

// VSCodeEntryDigest fingerprints what Bifrost owns in entry: all but apiKey and
// settings, ignoring key order and layout. A nil entry has an empty digest.
func VSCodeEntryDigest(entry json.RawMessage) (string, error) {
	if entry == nil {
		return "", nil
	}
	var owned map[string]any
	if err := json.Unmarshal(entry, &owned); err != nil {
		return "", fmt.Errorf("parse the VS Code Bifrost entry: %w", err)
	}
	for _, key := range vscodeUserKeys {
		delete(owned, key)
	}
	return canonicalDigest(owned)
}

// canonicalDigest fingerprints a decoded JSON value; object keys encode sorted.
func canonicalDigest(value any) (string, error) {
	body, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:]), nil
}

// VSCodeAPIKey returns the secret reference of entry, or "".
func VSCodeAPIKey(entry json.RawMessage) string {
	var provider struct {
		APIKey string `json:"apiKey"`
	}
	if json.Unmarshal(entry, &provider) != nil {
		return ""
	}
	return provider.APIKey
}

// VSCodeNewOrigins returns the model URL origins that entry to has and entry
// from lacks. VS Code sends the provider's key to each of them.
func VSCodeNewOrigins(from, to json.RawMessage) []string {
	known := vscodeOrigins(from)
	return slices.DeleteFunc(vscodeOrigins(to), func(origin string) bool { return slices.Contains(known, origin) })
}

// vscodeOrigins returns the distinct scheme://host of entry's model URLs.
func vscodeOrigins(entry json.RawMessage) []string {
	var provider struct {
		Models []struct {
			URL string `json:"url"`
		} `json:"models"`
	}
	if json.Unmarshal(entry, &provider) != nil {
		return nil
	}
	var origins []string
	for _, model := range provider.Models {
		if parsed, err := url.Parse(model.URL); err == nil && parsed.Host != "" {
			origins = append(origins, strings.ToLower(parsed.Scheme+"://"+parsed.Host))
		}
	}
	slices.Sort(origins)
	return slices.Compact(origins)
}

// sameJSON reports whether two values differ only in layout or key order.
func sameJSON(a, b json.RawMessage) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	var x, y any
	return json.Unmarshal(a, &x) == nil && json.Unmarshal(b, &y) == nil && reflect.DeepEqual(x, y)
}
