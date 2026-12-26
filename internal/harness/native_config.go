package harness

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/bytedance/sonic"
	"github.com/maximhq/bifrost/cli/internal/config"
)

// claudePreLaunch pins the selected model across Claude Code's model tiers.
// Tool search lets Claude load tool definitions on demand, while gateway model
// discovery lets it query models exposed by Bifrost's Anthropic-compatible
// endpoint. Existing user overrides always win.
func claudePreLaunch(_, _, model string, _ PriceLookup) ([]string, func(), error) {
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

// claudeWriteNativeConfig writes the bifrost endpoint, API key, and model
// into Claude Code's settings file (~/.claude/settings.json) so the same
// configuration is available when users launch Claude Code directly.
//
// It merges into the existing file, preserving any user-defined settings.
func claudeWriteNativeConfig(baseURL, apiKey, model string, _ PriceLookup) error {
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
	envMap["ANTHROPIC_AUTH_TOKEN"] = apiKey
	delete(envMap, "ANTHROPIC_API_KEY")
	if _, exists := envMap["ENABLE_TOOL_SEARCH"]; !exists {
		envMap["ENABLE_TOOL_SEARCH"] = "true"
	}
	if _, exists := envMap["CLAUDE_CODE_ENABLE_GATEWAY_MODEL_DISCOVERY"]; !exists {
		envMap["CLAUDE_CODE_ENABLE_GATEWAY_MODEL_DISCOVERY"] = "1"
	}
	delete(settings, "apiKeyHelper")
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
// Codex authentication, configuration, or session history.
func codexPreLaunch(baseURL, _ string, model string, _ PriceLookup) ([]string, func(), error) {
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
	if existing, readErr := os.ReadFile(sourceConfig); readErr == nil {
		if writeErr := config.WriteAtomic(targetConfig, existing, 0o600); writeErr != nil {
			cleanup()
			return nil, nil, fmt.Errorf("copy Codex config into temporary home: %w", writeErr)
		}
	} else if !errors.Is(readErr, os.ErrNotExist) {
		cleanup()
		return nil, nil, fmt.Errorf("read Codex config: %w", readErr)
	}
	if err := codexWriteConfigTOML(targetConfig, baseURL, "", model); err != nil {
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

// codexWriteNativeConfig writes the bifrost endpoint, API key, and model
// into Codex CLI's config file (~/.codex/config.toml) so the same
// configuration is available when users launch Codex directly.
//
// The virtual key is embedded as experimental_bearer_token on the custom
// provider, so Codex authenticates against Bifrost without requiring an
// OPENAI_API_KEY environment variable. auth.json is deliberately left
// untouched to avoid overwriting a user's existing OpenAI/ChatGPT login.
func codexWriteNativeConfig(baseURL, apiKey, model string, _ PriceLookup) error {
	dir, err := codexUserHome()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create codex config dir: %w", err)
	}

	return codexWriteConfigTOML(filepath.Join(dir, "config.toml"), baseURL, apiKey, model)
}

// codexWriteConfigTOML declares Bifrost as a custom Responses provider.
// Current Codex versions ignore OPENAI_BASE_URL and require a custom provider
// to disable OpenAI OAuth, so the provider table is part of the routing contract.
//
// When apiKey is non-empty (the native-configure path), the virtual key is
// written as experimental_bearer_token on the provider so Codex authenticates
// directly. When apiKey is empty (the pre-launch path), env_key =
// "OPENAI_API_KEY" is used instead because the launcher injects the key via
// the environment.
func codexWriteConfigTOML(path, baseURL, apiKey, model string) error {
	var existing []byte
	if b, err := os.ReadFile(path); err == nil {
		existing = b
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("read codex config: %w", err)
	}

	targets := map[string]string{"model_provider": "bifrost"}
	if m := strings.TrimSpace(model); m != "" {
		targets["model"] = m
	}
	existing = removeTopLevelTOMLKeys(existing, map[string]struct{}{
		"openai_base_url": {},
		"env_key":         {},
	})
	configured := setTopLevelTOMLKeys(existing, targets)
	providerURL := openAIBaseURL(baseURL)
	apiKey = strings.TrimSpace(apiKey)
	providerBody := []string{
		`name = "Bifrost"`,
		"base_url = " + tomlQuote(providerURL),
		`wire_api = "responses"`,
	}
	if apiKey != "" && apiKey != "dummy-key" {
		// Native configure: embed the virtual key so Codex authenticates
		// without needing OPENAI_API_KEY in the environment.
		providerBody = append(providerBody, "experimental_bearer_token = "+tomlQuote(apiKey))
	} else {
		// Pre-launch: the launcher injects the key via OPENAI_API_KEY.
		providerBody = append(providerBody, `env_key = "OPENAI_API_KEY"`)
	}
	providerBody = append(providerBody,
		`requires_openai_auth = false`,
		`supports_websockets = false`,
	)
	// A command-based [model_providers.bifrost.auth] would compete with the
	// credential written above, so drop it; other child tables such as
	// http_headers and query_params belong to the user and are kept.
	configured = removeTOMLTableTree(configured, "model_providers.bifrost.auth")
	configured = replaceTOMLTable(configured, "model_providers.bifrost", providerBody)
	return config.WriteAtomic(path, configured, 0o600)
}

// NativeConfigPaths is shared by writers and restoration receipts.
func NativeConfigPaths(agent string) ([]string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	agent = CanonicalID(agent)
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
		return []string{filepath.Join(dir, "models.json"), filepath.Join(dir, "settings.json"), filepath.Join(dir, "auth.json")}, nil
	case "antigravity":
		profile, err := antigravityShellProfile(home)
		if err != nil {
			return nil, err
		}
		return []string{filepath.Join(home, ".gemini", "antigravity-cli", "settings.json"), profile}, nil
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
	case "gemini":
		return []string{filepath.Join(home, ".gemini", "settings.json"), filepath.Join(home, ".gemini", ".env")}, nil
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

func opencodeWriteNativeConfig(baseURL, apiKey, model string, prices PriceLookup) error {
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
			switch strings.ToLower(name) {
			case "authorization", "x-bf-vk", "x-api-key":
				delete(headers, name)
			}
		}
	}
	options["baseURL"], options["apiKey"] = openAIBaseURL(baseURL), apiKey
	if model = strings.TrimSpace(model); model != "" {
		models, err := nativeObject(provider, "models")
		if err != nil {
			return err
		}
		if _, exists := models[model]; !exists {
			models[model] = map[string]any{"name": model}
		}
		if price, ok := prices.find(model); ok {
			entry, err := nativeObject(models, model)
			if err != nil {
				return err
			}
			entry["cost"] = price.opencodeCost()
		}
		settings["model"] = opencodeModelRef(model)
	}
	return writeNativeJSON(paths[0], settings)
}

func geminiWriteNativeConfig(baseURL, apiKey, model string, _ PriceLookup) error {
	paths, err := NativeConfigPaths("gemini")
	if err != nil {
		return err
	}
	settings, err := readNativeJSON(paths[0])
	if err != nil {
		return err
	}
	security, err := nativeObject(settings, "security")
	if err != nil {
		return err
	}
	auth, err := nativeObject(security, "auth")
	if err != nil {
		return err
	}
	auth["selectedType"] = "gemini-api-key"
	auth["useExternal"] = false
	if model = strings.TrimSpace(model); model != "" {
		modelSettings, err := nativeObject(settings, "model")
		if err != nil {
			return err
		}
		modelSettings["name"] = model
	}
	values := map[string]string{"GEMINI_API_KEY": apiKey, "GOOGLE_GEMINI_BASE_URL": baseURL}
	if model != "" {
		values["GEMINI_MODEL"] = model
	}
	var existing []byte
	if body, err := os.ReadFile(paths[1]); err == nil {
		existing = body
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	lines := strings.Split(strings.TrimSuffix(string(existing), "\n"), "\n")
	kept := make([]string, 0, len(lines)+len(values))
	for _, line := range lines {
		key, _, _ := strings.Cut(strings.TrimPrefix(strings.TrimSpace(line), "export "), "=")
		if _, replace := values[strings.TrimSpace(key)]; !replace {
			kept = append(kept, line)
		}
	}
	keys := make([]string, 0, len(values))
	for key, value := range values {
		if strings.ContainsAny(value, "\r\n\x00") {
			return fmt.Errorf("%s must not contain newlines or NUL", key)
		}
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		// Single quotes keep dollar signs and backslashes literal in dotenv.
		if strings.Contains(values[key], "'") {
			return fmt.Errorf("%s must not contain a single quote", key)
		}
		kept = append(kept, key+"='"+values[key]+"'")
	}
	if err := writeNativeJSON(paths[0], settings); err != nil {
		return err
	}
	return config.WriteAtomic(paths[1], []byte(strings.Join(kept, "\n")+"\n"), 0o600)
}

// openAIBaseURL includes the API version exactly once for OpenAI-compatible SDKs.
func openAIBaseURL(baseURL string) string {
	value := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if !strings.HasSuffix(value, "/v1") {
		value += "/v1"
	}
	return value
}
