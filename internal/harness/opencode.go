package harness

import (
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/bytedance/sonic"
)

// opencodePreLaunch writes a temporary OpenCode config when a model is set, to
// override the saved provider. encodedCommand is the credential command as a
// JSON array. The returned cleanup removes the file.
func opencodePreLaunch(baseURL, encodedCommand, model string, models ModelLookup) ([]string, func(), error) {
	model = strings.TrimSpace(model)
	if model == "" {
		return nil, nil, nil
	}
	var command []string
	if err := sonic.UnmarshalString(encodedCommand, &command); err != nil {
		return nil, nil, fmt.Errorf("parse the OpenCode credential command: %w", err)
	}

	listed, _ := models.Find(model)
	entries := map[string]any{}
	if err := setOpencodeModels(entries, listed); err != nil {
		return nil, nil, err
	}
	options := map[string]any{}
	settings := map[string]any{
		"$schema": "https://opencode.ai/config.json",
		"model":   bifrostModelRef(model),
		"provider": map[string]any{"bifrost": map[string]any{
			"npm":     "@ai-sdk/openai-compatible",
			"name":    "Bifrost",
			"options": options,
			"models":  entries,
		}},
	}
	if err := setOpencodeConnection(settings, options, baseURL, command); err != nil {
		return nil, nil, err
	}
	runtimeCfg, err := sonic.MarshalIndent(settings, "", "  ")
	if err != nil {
		return nil, nil, fmt.Errorf("marshal opencode config: %w", err)
	}

	f, err := os.CreateTemp("", "bifrost-opencode-*.json")
	if err != nil {
		return nil, nil, fmt.Errorf("create opencode config: %w", err)
	}
	if _, err := f.Write(runtimeCfg); err != nil {
		_ = f.Close()
		_ = os.Remove(f.Name())
		return nil, nil, fmt.Errorf("write opencode config: %w", err)
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(f.Name())
		return nil, nil, fmt.Errorf("close opencode config: %w", err)
	}

	return []string{"OPENCODE_CONFIG=" + f.Name()}, func() { _ = os.Remove(f.Name()) }, nil
}

// setOpencodeConnection points the provider options at baseURL. OpenCode runs
// command for its token. Without one, a placeholder keeps a saved command from
// sending its token there.
func setOpencodeConnection(settings, options map[string]any, baseURL string, command []string) error {
	headers, err := nativeObject(options, "headers")
	if err != nil {
		return err
	}
	maps.DeleteFunc(headers, func(name string, _ any) bool { return isAuthHeader(name) })
	delete(options, "apiKey")
	options["baseURL"] = openAIBaseURL(baseURL)
	if len(command) == 0 {
		options["apiKey"], headers["Authorization"] = "dummy-key", "Bearer dummy-key"
		return nil
	}
	identities, err := nativeObject(settings, "identities")
	if err != nil {
		return err
	}
	identities["bifrost"] = map[string]any{
		"type": "command", "name": "Bifrost",
		// JSON carries the expiry, until which OpenCode caches the token.
		"command": append(slices.Clone(command), "--format=json"),
	}
	headers["Authorization"] = "Bearer {identity:bifrost}"
	return nil
}

// setOpencodeModels adds models to a provider's entries and updates the price
// and limits of existing ones, keeping their other keys.
func setOpencodeModels(entries map[string]any, models []Model) error {
	for _, m := range models {
		if _, exists := entries[m.ID]; !exists {
			entries[m.ID] = map[string]any{"name": m.ID}
		}
		// OpenCode rejects a limit without both numbers.
		limited := m.ContextWindow > 0 && m.MaxOutput > 0
		if m.Price == nil && !limited {
			continue
		}
		entry, err := nativeObject(entries, m.ID)
		if err != nil {
			return err
		}
		if m.Price != nil {
			entry["cost"] = m.Price.opencodeCost()
		}
		if limited {
			limit, err := nativeObject(entry, "limit")
			if err != nil {
				return err
			}
			limit["context"], limit["output"] = m.ContextWindow, m.MaxOutput
		}
	}
	return nil
}

// opencodeRunArgs returns the launch flags. OpenCode rejects --model on the TUI,
// and its shared server ignores OPENCODE_CONFIG.
func opencodeRunArgs(string) []string {
	return []string{"--standalone"}
}

// bifrostModelRef returns the Opencode model reference.
func bifrostModelRef(model string) string {
	return "bifrost/" + strings.TrimSpace(model)
}

// opencodeWriteCommandConfig writes the Bifrost provider, its credential command
// and models into OpenCode's config file. No credential is stored.
func opencodeWriteCommandConfig(baseURL string, command []string, model string, models ModelLookup) error {
	paths, err := NativeConfigPaths("opencode")
	if err != nil {
		return err
	}
	settings, err := readNativeJSON(paths[0])
	if err != nil {
		return err
	}
	if strings.TrimSpace(model) == "" {
		current, _ := settings["model"].(string)
		if !strings.HasPrefix(current, "bifrost/") {
			return fmt.Errorf("OpenCode requires a model; pass --model provider/model")
		}
		model = strings.TrimPrefix(current, "bifrost/")
	}
	providers, err := nativeObject(settings, "provider")
	if err != nil {
		return err
	}
	provider, err := nativeObject(providers, "bifrost")
	if err != nil {
		return err
	}
	provider["npm"], provider["name"] = "@ai-sdk/openai-compatible", "Bifrost"
	options, err := nativeObject(provider, "options")
	if err != nil {
		return err
	}
	if err := setOpencodeConnection(settings, options, baseURL, command); err != nil {
		return err
	}
	// A providers.bifrost entry would replace the whole provider.bifrost entry.
	if native, ok := settings["providers"].(map[string]any); ok {
		delete(native, "bifrost")
	}
	if model = strings.TrimSpace(model); model != "" {
		entries, err := nativeObject(provider, "models")
		if err != nil {
			return err
		}
		listed, complete := models.Find(model)
		if complete {
			maps.DeleteFunc(entries, func(id string, _ any) bool {
				return !slices.ContainsFunc(listed, func(m Model) bool { return m.ID == id })
			})
		}
		if err := setOpencodeModels(entries, listed); err != nil {
			return err
		}
		settings["model"] = bifrostModelRef(model)
	}
	return writeNativeJSON(paths[0], settings)
}

// isAuthHeader reports whether a header carries a gateway credential.
func isAuthHeader(name string) bool {
	switch strings.ToLower(name) {
	case "authorization", "x-bf-vk", "x-api-key":
		return true
	}
	return false
}
