package harness

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/bytedance/sonic"
	"github.com/maximhq/bifrost/cli/internal/config"
)

// claudePreLaunch pins the selected model across Claude Code's model tiers.
// Tool search lets Claude load tool definitions on demand, while gateway model
// discovery lets it query models exposed by Bifrost's Anthropic-compatible
// endpoint. Existing user overrides always win.
func claudePreLaunch(_, _, model string, _ ModelLookup) ([]string, func(), error) {
	var env []string
	if _, exists := os.LookupEnv("ENABLE_TOOL_SEARCH"); !exists {
		env = append(env, "ENABLE_TOOL_SEARCH=true")
	}
	if _, exists := os.LookupEnv("CLAUDE_CODE_ENABLE_GATEWAY_MODEL_DISCOVERY"); !exists {
		env = append(env, "CLAUDE_CODE_ENABLE_GATEWAY_MODEL_DISCOVERY=1")
	}
	if model = strings.TrimSpace(model); model != "" {
		env = append(env, "ANTHROPIC_MODEL="+model)
		for key, value := range claudeModelEnv(model, nil) {
			env = append(env, key+"="+value)
		}
	}
	return env, func() {}, nil
}

// claudeWriteHelperConfig merges the bifrost endpoint, credential helper and
// model into Claude Code's settings file (~/.claude/settings.json), preserving
// any user-defined settings, so the same configuration is available when users
// launch Claude Code directly. No credential is stored.
func claudeWriteHelperConfig(baseURL, helperCommand, model string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("resolve home dir: %w", err)
	}

	dir := filepath.Join(home, ".claude")
	settingsPath := filepath.Join(dir, "settings.json")

	settings, err := readNativeJSON(settingsPath)
	if err != nil {
		return fmt.Errorf("read claude settings: %w", err)
	}

	// Get or create the env map
	envRaw, ok := settings["env"]
	var envMap map[string]any
	if ok {
		envMap, ok = envRaw.(map[string]any)
		if !ok {
			envMap = make(map[string]any)
		}
	} else {
		envMap = make(map[string]any)
	}

	envMap["ANTHROPIC_BASE_URL"] = baseURL
	// Empty values keep a key exported in the shell from beating the helper.
	envMap["ANTHROPIC_AUTH_TOKEN"] = ""
	envMap["ANTHROPIC_API_KEY"] = ""
	settings["apiKeyHelper"] = helperCommand
	if _, exists := envMap["ENABLE_TOOL_SEARCH"]; !exists {
		envMap["ENABLE_TOOL_SEARCH"] = "true"
	}
	if _, exists := envMap["CLAUDE_CODE_ENABLE_GATEWAY_MODEL_DISCOVERY"]; !exists {
		envMap["CLAUDE_CODE_ENABLE_GATEWAY_MODEL_DISCOVERY"] = "1"
	}
	if model = strings.TrimSpace(model); model != "" {
		for key, value := range claudeModelEnv(model, nil) {
			envMap[key] = value
		}
		envMap["ANTHROPIC_MODEL"] = model
		settings["model"] = model
	}

	settings["env"] = envMap

	b, err := sonic.MarshalIndent(settings, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal claude settings: %w", err)
	}

	if err := os.MkdirAll(dir, 0o755); err != nil { //nolint:gosec // G301: ~/.claude belongs to Claude Code, not to Bifrost
		return fmt.Errorf("create claude config dir: %w", err)
	}
	return config.WriteAtomic(settingsPath, b, 0o600)
}

// codexPreLaunch creates an isolated Codex home with a Bifrost Responses provider.
// Isolation prevents a launcher session from overwriting the user's persistent
// Codex authentication, configuration, or session history. encodedCommand is the
// credential command as a JSON array.
func codexPreLaunch(baseURL, encodedCommand, model string, _ ModelLookup) ([]string, func(), error) {
	var command []string
	if err := sonic.UnmarshalString(encodedCommand, &command); err != nil {
		return nil, nil, fmt.Errorf("parse the Codex credential command: %w", err)
	}
	temporaryHome, err := os.MkdirTemp("", "bifrost-codex-home-*")
	if err != nil {
		return nil, nil, fmt.Errorf("create temporary Codex home: %w", err)
	}
	cleanup := func() { _ = os.RemoveAll(temporaryHome) }
	sourceHome, err := codexUserHome()
	if err != nil {
		cleanup()
		return nil, nil, err
	}
	sourceConfig := filepath.Join(sourceHome, "config.toml")
	targetConfig := filepath.Join(temporaryHome, "config.toml")
	if err := codexWriteConfigTOML(sourceConfig, targetConfig, baseURL, command, model); err != nil {
		cleanup()
		return nil, nil, err
	}
	return []string{"CODEX_HOME=" + temporaryHome}, cleanup, nil
}

func codexUserHome() (string, error) {
	if configured := strings.TrimSpace(os.Getenv("CODEX_HOME")); configured != "" {
		return filepath.Abs(configured)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve home dir: %w", err)
	}
	return filepath.Join(home, ".codex"), nil
}

// codexWriteCommandConfig writes the bifrost endpoint, credential command and
// model into Codex CLI's config file (~/.codex/config.toml) so the same
// configuration is available when users launch Codex directly. No credential is
// stored, and auth.json is left untouched to avoid overwriting a user's existing
// OpenAI/ChatGPT login.
func codexWriteCommandConfig(baseURL string, command []string, model string, _ ModelLookup) error {
	dir, err := codexUserHome()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create codex config dir: %w", err)
	}

	path := filepath.Join(dir, "config.toml")
	return codexWriteConfigTOML(path, path, baseURL, command, model)
}

// codexWriteConfigTOML reads the config at source, which may not exist, and
// writes it to target with Bifrost declared as a custom Responses provider.
// Current Codex versions ignore OPENAI_BASE_URL and require a custom provider
// to disable OpenAI OAuth, so the provider table is part of the routing contract.
//
// Codex runs command for its bearer token. An empty command is for a gateway
// that needs no credential.
func codexWriteConfigTOML(source, target, baseURL string, command []string, model string) error {
	var existing []byte
	if b, err := os.ReadFile(source); err == nil {
		existing = b
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("read codex config: %w", err)
	}

	return writeTOMLEdit(source, target, existing, "bifrost", func(data []byte) []byte {
		return codexEditConfig(data, baseURL, command, model)
	})
}

// codexEditConfig returns existing with the Bifrost provider selected and declared.
func codexEditConfig(existing []byte, baseURL string, command []string, model string) []byte {
	targets := map[string]string{"model_provider": "bifrost"}
	if m := strings.TrimSpace(model); m != "" {
		targets["model"] = m
	}
	existing = removeTopLevelTOMLKeys(existing, map[string]struct{}{
		"openai_base_url": {},
		"env_key":         {},
	})
	configured := setTopLevelTOMLKeys(existing, targets)
	providerBody := []string{
		`name = "Bifrost"`,
		"base_url = " + tomlQuote(openAIBaseURL(baseURL)),
		`wire_api = "responses"`,
		`requires_openai_auth = false`,
		`supports_websockets = false`,
	}
	// Codex refuses auth next to another credential, and an earlier auth table
	// or its children would compete with this one. Other child tables such as
	// http_headers and query_params belong to the user and are kept.
	configured = removeTOMLTableTree(configured, "model_providers.bifrost.auth")
	configured = replaceTOMLTable(configured, "model_providers.bifrost", providerBody)
	if len(command) == 0 {
		return configured
	}
	args := make([]string, 0, len(command)-1)
	for _, arg := range command[1:] {
		args = append(args, tomlQuote(arg))
	}
	return replaceTOMLTable(configured, "model_providers.bifrost.auth", []string{
		"command = " + tomlQuote(command[0]),
		"args = [" + strings.Join(args, ", ") + "]",
		// Printing the token may refresh it; Codex waits only 5 s by default.
		"timeout_ms = 30000",
	})
}

// NativeConfigPaths is shared by writers and restoration receipts.
func NativeConfigPaths(agent string) ([]string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	switch agent {
	case "pi":
		dir := strings.TrimSpace(os.Getenv("PI_CODING_AGENT_DIR"))
		if dir == "" {
			dir = filepath.Join(home, ".pi", "agent")
		}
		dir, err = filepath.Abs(dir)
		if err != nil {
			return nil, err
		}
		return []string{filepath.Join(dir, "models.json"), filepath.Join(dir, "settings.json"), filepath.Join(dir, "extensions", PiExtensionName)}, nil
	case "copilot":
		return copilotPaths(home)
	case "claude":
		return []string{filepath.Join(home, ".claude", "settings.json")}, nil
	case "vscode":
		dir, err := os.UserConfigDir()
		if err != nil {
			return nil, err
		}
		return []string{filepath.Join(dir, "Code", "User", "chatLanguageModels.json")}, nil
	case "codex":
		dir, err := codexUserHome()
		if err != nil {
			return nil, err
		}
		return []string{filepath.Join(dir, "config.toml")}, nil
	case "opencode":
		if path := strings.TrimSpace(os.Getenv("OPENCODE_CONFIG")); path != "" {
			absolute, err := filepath.Abs(path)
			return []string{absolute}, err
		}
		dir := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME"))
		if dir == "" {
			dir = filepath.Join(home, ".config")
		}
		path := filepath.Join(dir, "opencode", "opencode.json")
		if _, err := os.Stat(path + "c"); err == nil {
			path += "c"
		} else if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		return []string{path}, nil
	default:
		return nil, fmt.Errorf("agent %q has no persistent configuration manifest", agent)
	}
}

// readNativeJSON refuses malformed settings instead of replacing user data.
func readNativeJSON(path string) (map[string]any, error) {
	settings := map[string]any{}
	body, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return settings, nil
	}
	if err != nil {
		return nil, err
	}
	return parseNativeJSON(path, body)
}

// parseNativeJSON parses the JSONC contents of a settings file.
func parseNativeJSON(path string, body []byte) (map[string]any, error) {
	settings := map[string]any{}
	normalized := normalizeJSONC(body)
	if len(bytes.TrimSpace(normalized)) == 0 {
		return settings, nil
	}
	if err := sonic.Unmarshal(normalized, &settings); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	if settings == nil {
		return nil, fmt.Errorf("%s must contain a JSON object", path)
	}
	return settings, nil
}

func nativeObject(parent map[string]any, key string) (map[string]any, error) {
	if value, exists := parent[key]; exists {
		object, ok := value.(map[string]any)
		if !ok || object == nil {
			return nil, fmt.Errorf("configuration field %s must be an object", key)
		}
		return object, nil
	}
	object := map[string]any{}
	parent[key] = object
	return object, nil
}

func writeNativeJSON(path string, value map[string]any) error {
	body, err := sonic.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return config.WriteAtomic(path, append(body, '\n'), 0o600)
}

// openAIBaseURL includes the API version exactly once for OpenAI-compatible SDKs.
func openAIBaseURL(baseURL string) string {
	value := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if !strings.HasSuffix(value, "/v1") {
		value += "/v1"
	}
	return value
}
