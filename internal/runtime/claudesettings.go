package runtime

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// claudeLaunchSettings writes the --settings file of a Claude launch. Claude
// ranks its saved settings above the process environment, so the file repeats
// what the launch decided: the gateway, the credential and the managed
// variables. An empty value switches off a saved one. Everything else comes from
// the user's settings.json, except what the project sets, and from a --settings
// argument, which is removed from the returned agent arguments.
func claudeLaunchSettings(spec LaunchSpec, env, managed []string) (rest []string, path string, cleanup func(), err error) {
	rest, flag := cutSettingsFlag(spec.Args)
	settings := carriedSettings(spec.Dir, rest)
	if flag != "" {
		own, err := readSettingsValue(flag)
		if err != nil {
			return nil, "", nil, err
		}
		mergeSettings(settings, own)
	}
	launch := map[string]any{}
	for _, name := range append([]string{"ANTHROPIC_BASE_URL", "ANTHROPIC_AUTH_TOKEN", "ANTHROPIC_API_KEY"}, managed...) {
		launch[name] = lookupEnv(env, name)
	}
	helper, err := launchHelperCommand(spec)
	if err != nil {
		return nil, "", nil, err
	}
	mergeSettings(settings, map[string]any{"apiKeyHelper": helper, "env": launch})

	body, err := json.Marshal(settings)
	if err != nil {
		return nil, "", nil, fmt.Errorf("encode temporary Claude settings: %w", err)
	}
	dir, err := os.MkdirTemp("", "bifrost-claude-*")
	if err != nil {
		return nil, "", nil, fmt.Errorf("create temporary Claude settings: %w", err)
	}
	cleanup = func() { _ = os.RemoveAll(dir) }
	path = filepath.Join(dir, "settings.json")
	if err := os.WriteFile(path, body, 0o600); err != nil {
		cleanup()
		return nil, "", nil, fmt.Errorf("write temporary Claude settings: %w", err)
	}
	return rest, path, cleanup, nil
}

// carriedSettings returns what the temporary file takes from the user's
// settings.json: nothing when --setting-sources leaves it out, and nothing the
// project sets, because --settings would outrank it. Claude reads the user file
// itself, so leaving a value out loses none.
func carriedSettings(launchDir string, args []string) map[string]any {
	if sources, ok := flagValue(args, "--setting-sources"); ok && !slices.Contains(strings.Split(sources, ","), "user") {
		return map[string]any{}
	}
	settings := savedClaudeSettings()
	dir := launchDir
	if dir == "" {
		var err error
		if dir, err = os.Getwd(); err != nil {
			return settings
		}
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return settings
	}
	dropSettings(settings, settingsFile(filepath.Join(dir, ".claude", "settings.json")))
	// Claude also reads settings.local.json from parent directories.
	for {
		dropSettings(settings, settingsFile(filepath.Join(dir, ".claude", "settings.local.json")))
		parent := filepath.Dir(dir)
		if parent == dir {
			return settings
		}
		dir = parent
	}
}

// flagValue returns the last value of the flag name in args, up to "--".
func flagValue(args []string, name string) (value string, found bool) {
	for i := 0; i < len(args) && args[i] != "--"; i++ {
		if inline, ok := strings.CutPrefix(args[i], name+"="); ok {
			value, found = inline, true
		} else if args[i] == name && i+1 < len(args) {
			value, found = args[i+1], true
		}
	}
	return value, found
}

// savedClaudeSettings returns the user's settings.json.
func savedClaudeSettings() map[string]any {
	dir := os.Getenv("CLAUDE_CONFIG_DIR")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return map[string]any{}
		}
		dir = filepath.Join(home, ".claude")
	}
	return settingsFile(filepath.Join(dir, "settings.json"))
}

// settingsFile reads a settings file. A missing or malformed one gives nothing:
// Claude reads it too and reports its errors.
func settingsFile(path string) map[string]any {
	body, err := os.ReadFile(path)
	if err != nil {
		return map[string]any{}
	}
	settings, err := parseSettings(body)
	if err != nil {
		return map[string]any{}
	}
	return settings
}

// dropSettings removes from settings every value that other sets, looking into
// nested objects.
func dropSettings(settings, other map[string]any) {
	for key, value := range other {
		nested, ok := value.(map[string]any)
		current, exists := settings[key].(map[string]any)
		if ok && exists {
			dropSettings(current, nested)
			continue
		}
		delete(settings, key)
	}
}

// readSettingsValue parses a --settings value: inline JSON or a file path.
func readSettingsValue(value string) (map[string]any, error) {
	body := []byte(value)
	if !strings.HasPrefix(strings.TrimSpace(value), "{") {
		var err error
		if body, err = os.ReadFile(value); err != nil {
			return nil, fmt.Errorf("read Claude --settings: %w", err)
		}
	}
	settings, err := parseSettings(body)
	if err != nil {
		return nil, fmt.Errorf("parse Claude --settings: %w", err)
	}
	return settings, nil
}

// parseSettings decodes a JSON object, keeping numbers exactly.
func parseSettings(body []byte) (map[string]any, error) {
	// PowerShell writes a byte order mark, which Claude accepts.
	decoder := json.NewDecoder(bytes.NewReader(bytes.TrimPrefix(body, []byte("\ufeff"))))
	decoder.UseNumber()
	settings := map[string]any{}
	if err := decoder.Decode(&settings); err != nil {
		return nil, err
	}
	if settings == nil {
		return map[string]any{}, nil
	}
	return settings, nil
}

// mergeSettings copies over into settings, merging nested objects.
func mergeSettings(settings, over map[string]any) {
	for key, value := range over {
		nested, ok := value.(map[string]any)
		current, exists := settings[key].(map[string]any)
		if ok && exists {
			mergeSettings(current, nested)
			continue
		}
		settings[key] = value
	}
}

// cutSettingsFlag removes --settings from args up to "--" and returns the last
// value given.
func cutSettingsFlag(args []string) (rest []string, value string) {
	for i := 0; i < len(args); i++ {
		if args[i] == "--" {
			return append(rest, args[i:]...), value
		}
		if inline, ok := strings.CutPrefix(args[i], "--settings="); ok {
			value = inline
		} else if args[i] == "--settings" && i+1 < len(args) {
			i++
			value = args[i]
		} else {
			rest = append(rest, args[i])
		}
	}
	return rest, value
}

// lookupEnv returns the value of name in env, or "".
func lookupEnv(env []string, name string) string {
	for _, entry := range env {
		if key, value, _ := strings.Cut(entry, "="); strings.EqualFold(key, name) {
			return value
		}
	}
	return ""
}
