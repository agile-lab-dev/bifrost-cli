package harness

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/bytedance/sonic"
)

// opencodePreLaunch writes temporary OpenCode config files when Bifrost needs
// to override runtime model/provider settings and/or supply an adaptive TUI
// theme. The returned cleanup removes any generated temp files after exit.
func opencodePreLaunch(baseURL, apiKey, model string, models ModelLookup) ([]string, func(), error) {
	var env []string
	var cleanupFns []func()

	tuiEnv, tuiCleanup, err := opencodeTUIPreLaunch()
	if err != nil {
		return nil, nil, err
	}
	env = append(env, tuiEnv...)
	if tuiCleanup != nil {
		cleanupFns = append(cleanupFns, tuiCleanup)
	}

	model = strings.TrimSpace(model)
	if model == "" {
		return env, combineCleanup(cleanupFns), nil
	}

	listed, _ := models.Find(model)
	entries := map[string]any{}
	if err := setOpencodeModels(entries, listed); err != nil {
		return nil, nil, err
	}
	runtimeCfg, err := sonic.MarshalIndent(map[string]any{
		"$schema": "https://opencode.ai/config.json",
		"model":   bifrostModelRef(model),
		"provider": map[string]any{"bifrost": map[string]any{
			"npm":     "@ai-sdk/openai-compatible",
			"name":    "Bifrost",
			"options": map[string]any{"baseURL": openAIBaseURL(baseURL), "apiKey": strings.TrimSpace(apiKey)},
			"models":  entries,
		}},
	}, "", "  ")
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

	env = append(env, "OPENCODE_CONFIG="+f.Name())
	cleanupFns = append(cleanupFns, func() { _ = os.Remove(f.Name()) })
	return env, combineCleanup(cleanupFns), nil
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

// opencodeMajorVersion detects the installed OpenCode major version once.
var opencodeMajorVersion = sync.OnceValue(func() int {
	return parseMajorVersion(DetectVersion(Harness{Binary: "opencode"}))
})

var majorVersionPattern = regexp.MustCompile(`(\d+)\.\d+`)

// parseMajorVersion returns 0 when the output has no version.
func parseMajorVersion(out string) int {
	m := majorVersionPattern.FindStringSubmatch(out)
	if m == nil {
		return 0
	}
	n, _ := strconv.Atoi(m[1])
	return n
}

// opencodeRunArgs returns the launch flags for the installed OpenCode version.
func opencodeRunArgs(model string) []string {
	return opencodeArgs(opencodeMajorVersion(), model)
}

// opencodeArgs returns the launch flags for one OpenCode major version.
func opencodeArgs(major int, model string) []string {
	// OpenCode 2.x rejects --model on the TUI and its shared server ignores OPENCODE_CONFIG.
	if major >= 2 {
		return []string{"--standalone"}
	}
	if strings.TrimSpace(model) == "" {
		return nil
	}
	return []string{"--model", bifrostModelRef(model)}
}

// bifrostModelRef returns the Opencode model reference.
func bifrostModelRef(model string) string {
	return "bifrost/" + strings.TrimSpace(model)
}

// opencodeTUIPreLaunch loads the Opencode TUI config from the user's home directory.
func opencodeTUIPreLaunch() ([]string, func(), error) {
	path, err := opencodeTUIConfigPath()
	if err != nil {
		return nil, nil, fmt.Errorf("resolve opencode tui config: %w", err)
	}

	cfg, hasTheme, err := loadOpencodeTUIConfig(path)
	if err != nil {
		return nil, nil, err
	}
	if hasTheme {
		return nil, nil, nil
	}
	if cfg == nil {
		cfg = map[string]any{}
	}
	cfg["theme"] = "system"

	b, err := sonic.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return nil, nil, fmt.Errorf("marshal opencode tui config: %w", err)
	}

	f, err := os.CreateTemp("", "bifrost-opencode-tui-*.json")
	if err != nil {
		return nil, nil, fmt.Errorf("create opencode tui config: %w", err)
	}
	if _, err := f.Write(b); err != nil {
		_ = f.Close()
		_ = os.Remove(f.Name())
		return nil, nil, fmt.Errorf("write opencode tui config: %w", err)
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(f.Name())
		return nil, nil, fmt.Errorf("close opencode tui config: %w", err)
	}

	return []string{"OPENCODE_TUI_CONFIG=" + f.Name()}, func() { _ = os.Remove(f.Name()) }, nil
}

// opencodeTUIConfigPath returns the path to the Opencode TUI config.
func opencodeTUIConfigPath() (string, error) {
	if xdg := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME")); xdg != "" {
		return filepath.Join(xdg, "opencode", "tui.json"), nil
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "opencode", "tui.json"), nil
}

// loadOpencodeTUIConfig loads the Opencode TUI config from the given path.
func loadOpencodeTUIConfig(path string) (map[string]any, bool, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("read opencode tui config: %w", err)
	}

	normalized := normalizeJSONC(b)
	if len(bytes.TrimSpace(normalized)) == 0 {
		return map[string]any{}, false, nil
	}

	var cfg map[string]any
	if err := sonic.Unmarshal(normalized, &cfg); err != nil {
		return nil, false, fmt.Errorf("parse opencode tui config: %w", err)
	}
	theme, ok := cfg["theme"]
	return cfg, ok && strings.TrimSpace(fmt.Sprint(theme)) != "", nil
}

// combineCleanup combines multiple cleanup functions into a single function.
func combineCleanup(cleanups []func()) func() {
	return func() {
		for i := len(cleanups) - 1; i >= 0; i-- {
			if cleanups[i] != nil {
				cleanups[i]()
			}
		}
	}
}

func opencodeWriteNativeConfig(baseURL, apiKey, model string, models ModelLookup) error {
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
	if _, exists := options["headers"]; exists {
		headers, err := nativeObject(options, "headers")
		if err != nil {
			return err
		}
		for name := range headers {
			if isAuthHeader(name) {
				delete(headers, name)
			}
		}
	}
	options["baseURL"], options["apiKey"] = openAIBaseURL(baseURL), apiKey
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
