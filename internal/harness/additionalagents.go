package harness

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/maximhq/bifrost/cli/internal/config"
	"github.com/maximhq/bifrost/cli/internal/envvar"
)

// Provider contracts and upstream references are recorded in cli/HARNESS_SOURCES.md.
func piWriteCommandConfig(baseURL string, command []string, model string, models ModelLookup) error {
	paths, err := NativeConfigPaths("pi")
	if err != nil {
		return err
	}
	return writePiConfig(paths, baseURL, command, model, models)
}

// writePiConfig writes the models, settings and extension files named by paths.
// None of them holds a credential.
func writePiConfig(paths []string, baseURL string, command []string, model string, models ModelLookup) error {
	catalog, err := readNativeJSON(paths[0])
	if err != nil {
		return err
	}
	settings, err := readNativeJSON(paths[1])
	if err != nil {
		return err
	}
	model = strings.TrimSpace(model)
	if model == "" && settings["defaultProvider"] == "bifrost" {
		model, _ = settings["defaultModel"].(string)
	}
	if model == "" {
		return fmt.Errorf("Pi requires a model; pass --model provider/model") //nolint:staticcheck // ST1005: Pi is a product name
	}
	providers, err := nativeObject(catalog, "providers")
	if err != nil {
		return err
	}
	// Replace only our provider. With a model list this removes stale per-model
	// URLs, headers and keys; without one the previous models are kept as they are.
	// A saved project selector is kept so a plain reconfigure does not drop
	// project attribution; WriteProjectConfig replaces it when one is given.
	found, listed := models.Find(model)
	entries := make([]any, len(found))
	for i, m := range found {
		entries[i] = m.piEntry()
	}
	previous, _ := providers["bifrost"].(map[string]any)
	if !listed {
		// Without a list, entries holds only the selected model.
		entries = piKeepModels(previous, model, entries[0])
	}
	provider := map[string]any{
		"name": "Bifrost", "baseUrl": openAIBaseURL(baseURL), "api": "openai-completions", "authHeader": true,
		"apiKey": piPlaceholderKey,
		"models": entries,
	}
	if headers, ok := previous["headers"].(map[string]any); ok {
		kept := map[string]any{}
		for key, value := range headers {
			if config.IsProjectHeader(key) {
				kept[key] = value
			}
		}
		if len(kept) > 0 {
			provider["headers"] = kept
		}
	}
	providers["bifrost"] = provider
	settings["defaultProvider"], settings["defaultModel"] = "bifrost", model
	for i, value := range []map[string]any{catalog, settings} {
		if err := writeNativeJSON(paths[i], value); err != nil {
			return err
		}
	}
	return writePiExtension(paths[2], command)
}

// piKeepModels returns the models of the previous provider, followed by entry if
// none of them has its id.
func piKeepModels(previous map[string]any, id string, entry any) []any {
	kept, _ := previous["models"].([]any)
	if slices.ContainsFunc(kept, func(model any) bool {
		m, ok := model.(map[string]any)
		return ok && m["id"] == id
	}) {
		return kept
	}
	return append(kept, entry)
}

// A temporary agent directory keeps Pi's native config untouched while retaining
// access to existing resources, sessions and credentials. It holds no
// credential of Bifrost's: the extension asks for one on each request.
func piPreLaunch(baseURL, _, model string, models ModelLookup) ([]string, func(), error) {
	paths, err := NativeConfigPaths("pi")
	if err != nil {
		return nil, nil, err
	}
	dir, err := os.MkdirTemp("", "bifrost-pi-")
	if err != nil {
		return nil, nil, err
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	if err := piLaunchDir(dir, paths[:2], baseURL, model, models); err != nil {
		cleanup()
		return nil, nil, err
	}
	// The extension takes the launch's command only under this directory.
	return []string{"PI_CODING_AGENT_DIR=" + dir, envvar.PiAuthDir + "=" + dir}, cleanup, nil
}

// piLaunchDir fills dir with copies of the models and settings files, the
// extension, and links to everything else in the user's agent directory.
func piLaunchDir(dir string, paths []string, baseURL, model string, models ModelLookup) error {
	source := filepath.Dir(paths[0])
	if err := os.MkdirAll(filepath.Join(source, "sessions"), 0o700); err != nil {
		return err
	}
	// Only existing files are linked, so a first trust decision needs the file.
	if err := createIfMissing(filepath.Join(source, "trust.json"), "{}\n"); err != nil {
		return err
	}
	entries, err := os.ReadDir(source)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	for _, entry := range entries {
		switch entry.Name() {
		case "models.json", "settings.json", PiExtensionName:
			continue
		}
		if err := os.Symlink(filepath.Join(source, entry.Name()), filepath.Join(dir, entry.Name())); err != nil {
			return err
		}
	}
	tempPaths := []string{filepath.Join(dir, "models.json"), filepath.Join(dir, "settings.json"), filepath.Join(dir, PiExtensionName)}
	for i, path := range paths {
		body, err := os.ReadFile(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		if err := config.WriteAtomic(tempPaths[i], body, 0o600); err != nil {
			return err
		}
	}
	if err := writePiConfig(tempPaths, baseURL, nil, model, models); err != nil {
		return err
	}
	return piListExtension(tempPaths[1], tempPaths[2])
}

// createIfMissing writes body to path unless something is already there.
func createIfMissing(path, body string) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, os.ErrExist) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = file.WriteString(body)
	return errors.Join(err, file.Close())
}

// piListExtension adds extension to the settings, so child Pi processes load it too.
func piListExtension(settingsPath, extension string) error {
	settings, err := readNativeJSON(settingsPath)
	if err != nil {
		return err
	}
	listed, _ := settings["extensions"].([]any)
	settings["extensions"] = append([]any{extension}, listed...)
	return writeNativeJSON(settingsPath, settings)
}
