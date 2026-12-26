package harness

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/bytedance/sonic"
)

// opencodePreLaunch writes temporary OpenCode config files when Bifrost needs
// to override runtime model/provider settings and/or supply an adaptive TUI
// theme. The returned cleanup removes any generated temp files after exit.
func opencodePreLaunch(baseURL, apiKey, model string, prices PriceLookup) ([]string, func(), error) {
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

	entry := map[string]any{"name": model}
	if price, ok := prices.find(model); ok {
		entry["cost"] = price.opencodeCost()
	}
	runtimeCfg, err := sonic.MarshalIndent(map[string]any{
		"$schema": "https://opencode.ai/config.json",
		"model":   opencodeModelRef(model),
		"provider": map[string]any{"bifrost": map[string]any{
			"npm":     "@ai-sdk/openai-compatible",
			"name":    "Bifrost",
			"options": map[string]any{"baseURL": openAIBaseURL(baseURL), "apiKey": strings.TrimSpace(apiKey)},
			"models":  map[string]any{model: entry},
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
	return []string{"--model", opencodeModelRef(model)}
}

// opencodeModelRef returns the Opencode model reference.
func opencodeModelRef(model string) string {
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
