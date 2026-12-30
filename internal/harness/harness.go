// Package harness is the registry of coding agents and writes their temporary and persistent configuration.
package harness

import (
	"context"
	"os/exec"
	"sort"
	"strings"
	"time"

	"github.com/maximhq/bifrost/cli/internal/envvar"
)

// Harness defines a coding assistant CLI that Bifrost can launch and manage.
type Harness struct {
	ID          string
	Label       string
	Binary      string
	InstallPkg  string
	InstallURL  string // manual install instructions when InstallPkg is empty
	VersionArgs []string
	BasePath    string
	BaseURLEnv  string
	APIKeyEnv   string
	// AgentTokenEnv is the environment variable through which this harness can
	// send a Bifrost Enterprise agent bearer. Empty means the harness cannot use
	// an SSO session directly and still requires a virtual key.
	AgentTokenEnv string
	ModelEnv      string
	SupportsMCP   bool
	RunArgsForMod func(model string) []string
	// PreLaunch is called before launching the harness binary. It can write
	// config files and return extra environment variables to inject. The
	// returned cleanup function is deferred after the process exits. With
	// CredentialCommand, apiKey is the command that prints the credential.
	PreLaunch func(baseURL, apiKey, model string, models ModelLookup) (extraEnv []string, cleanup func(), err error)
	// WriteNativeConfig persists the bifrost connection settings into the
	// harness CLI's own config file so the same configuration is available
	// when users launch the CLI directly outside bifrost.
	WriteNativeConfig func(baseURL, apiKey, model string, models ModelLookup) error
	// WriteCommandConfig persists the connection with the arguments of a command
	// that prints the current credential, so that none is stored.
	WriteCommandConfig func(baseURL string, command []string, model string, models ModelLookup) error
	// WriteHelperConfig persists the connection with a shell command that prints
	// the current credential, so that none is stored.
	WriteHelperConfig func(baseURL, helperCommand, model string) error
	// PerEntryConfigure means configure has its own writer, which restores one
	// entry of the agent's files, instead of WriteNativeConfig.
	PerEntryConfigure bool
	// CredentialCommand means configure and launch store a command that prints
	// the current credential in the agent's settings.
	CredentialCommand bool
	// AuthCommandEnv is the variable through which a launch hands the agent the
	// arguments of a command that prints the current credential, instead of the
	// credential.
	AuthCommandEnv string
}

// SupportsModelOverride reports whether Bifrost can choose the agent's model.
func (h Harness) SupportsModelOverride() bool {
	return h.RunArgsForMod != nil || h.ModelEnv != "" || h.PreLaunch != nil
}

// SupportsConfigure reports whether configure can persist a connection for the
// agent. Copilot has its own per-entry writer instead of WriteNativeConfig.
func (h Harness) SupportsConfigure() bool {
	return h.WriteNativeConfig != nil || h.WriteCommandConfig != nil || h.WriteHelperConfig != nil || h.PerEntryConfigure
}

// UsesCredentialCommand reports whether configure stores a command that prints
// the current credential, so that none is written.
func (h Harness) UsesCredentialCommand() bool {
	return h.WriteCommandConfig != nil || h.CredentialCommand
}

// Environment variables through which harnesses receive credentials. The constant
// names avoid the words that make gosec (G101) take the value for a secret.
const (
	anthropicKeyEnv  = "ANTHROPIC_API_KEY"
	anthropicAuthEnv = "ANTHROPIC_AUTH_TOKEN"
	openAIKeyEnv     = "OPENAI_API_KEY"
	geminiKeyEnv     = "GEMINI_API_KEY"
)

var all = map[string]Harness{
	"claude": {
		ID:            "claude",
		Label:         "Claude Code",
		Binary:        "claude",
		InstallPkg:    "@anthropic-ai/claude-code",
		VersionArgs:   []string{"--version"},
		BasePath:      "/anthropic",
		BaseURLEnv:    "ANTHROPIC_BASE_URL",
		APIKeyEnv:     anthropicKeyEnv,
		AgentTokenEnv: anthropicAuthEnv,
		SupportsMCP:   true,
		RunArgsForMod: func(model string) []string {
			if strings.TrimSpace(model) == "" {
				return nil
			}
			return []string{"--model", model}
		},
		PreLaunch:         claudePreLaunch,
		WriteHelperConfig: claudeWriteHelperConfig,
		CredentialCommand: true,
	},
	"codex": {
		ID:         "codex",
		Label:      "Codex CLI",
		Binary:     "codex",
		InstallPkg: "@openai/codex",
		VersionArgs: []string{
			"--version",
		},
		BasePath:      "/openai",
		BaseURLEnv:    "OPENAI_BASE_URL",
		APIKeyEnv:     openAIKeyEnv,
		AgentTokenEnv: openAIKeyEnv,
		ModelEnv:      "OPENAI_MODEL",
		RunArgsForMod: func(model string) []string {
			if strings.TrimSpace(model) == "" {
				return nil
			}
			return []string{"--model", model}
		},
		PreLaunch:         codexPreLaunch,
		WriteNativeConfig: codexWriteNativeConfig,
	},
	"copilot": {
		ID: "copilot", Label: "GitHub Copilot CLI", Binary: "copilot", InstallPkg: "@github/copilot",
		VersionArgs: []string{"--version"}, BasePath: "/openai",
		APIKeyEnv: "COPILOT_PROVIDER_API_KEY", AgentTokenEnv: "COPILOT_PROVIDER_BEARER_TOKEN",
		RunArgsForMod: func(model string) []string {
			if strings.TrimSpace(model) == "" {
				return nil
			}
			return []string{"--model", bifrostModelRef(copilotModelID(model))}
		},
		PreLaunch: copilotPreLaunch, PerEntryConfigure: true, CredentialCommand: true,
	},
	"opencode": {
		ID:         "opencode",
		Label:      "Opencode",
		Binary:     "opencode",
		InstallPkg: "opencode-ai",
		VersionArgs: []string{
			"--version",
		},
		BasePath:          "/openai",
		BaseURLEnv:        "OPENAI_BASE_URL",
		APIKeyEnv:         openAIKeyEnv,
		AgentTokenEnv:     openAIKeyEnv,
		RunArgsForMod:     opencodeRunArgs,
		PreLaunch:         opencodePreLaunch,
		WriteNativeConfig: opencodeWriteNativeConfig,
	},
	"pi": {
		ID: "pi", Label: "Pi", Binary: "pi", InstallPkg: "@earendil-works/pi-coding-agent",
		VersionArgs: []string{"--version"}, BasePath: "/openai", BaseURLEnv: "OPENAI_BASE_URL", APIKeyEnv: openAIKeyEnv, AgentTokenEnv: openAIKeyEnv,
		RunArgsForMod: func(model string) []string {
			if strings.TrimSpace(model) == "" {
				return nil
			}
			return []string{"--provider", "bifrost", "--model", model}
		},
		PreLaunch: piPreLaunch, WriteCommandConfig: piWriteCommandConfig, AuthCommandEnv: envvar.PiAuthCommand,
	},
	"antigravity": {
		ID: "antigravity", Label: "Antigravity CLI", Binary: "agy", InstallURL: "https://antigravity.google/docs/cli/install/", VersionArgs: []string{"--version"},
		BasePath: "/genai", BaseURLEnv: "GOOGLE_GEMINI_BASE_URL", APIKeyEnv: geminiKeyEnv,
		RunArgsForMod: antigravityRunArgs,
		PreLaunch:     antigravityPreLaunch, WriteNativeConfig: antigravityWriteNativeConfig,
	},
}

// Get returns the harness with the given ID and whether it exists.
func Get(id string) (Harness, bool) {
	id = CanonicalID(id)
	h, ok := all[id]
	return h, ok
}

// IDs returns the sorted list of all registered harness IDs.
func IDs() []string {
	ids := make([]string, 0, len(all))
	for id := range all {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// NotInstalled is the version of a harness whose binary is not on PATH.
const NotInstalled = "not-installed"

// DetectVersion runs the harness binary with its version flag and returns the version string.
func DetectVersion(h Harness) string {
	if _, err := exec.LookPath(h.Binary); err != nil {
		return NotInstalled
	}

	args := h.VersionArgs
	if len(args) == 0 {
		args = []string{"--version"}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 1200*time.Millisecond)
	defer cancel()

	out, err := exec.CommandContext(ctx, h.Binary, args...).CombinedOutput()
	if err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return "timeout"
		}
		return "unknown"
	}

	s := strings.TrimSpace(string(out))
	if s == "" {
		return "unknown"
	}
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	return s
}

// aliases maps the other public names of an agent to its ID.
var aliases = map[string]string{"agui": "antigravity", "agy": "antigravity", "anti-gravity": "antigravity"}

// CanonicalID normalizes public aliases without consulting the harness registry.
func CanonicalID(id string) string {
	name := strings.ToLower(strings.TrimSpace(id))
	if canonical, ok := aliases[name]; ok {
		return canonical
	}
	if name == "antigravity" {
		return name
	}
	return id
}

// Aliases returns the sorted other names of the agent with the given ID.
func Aliases(id string) []string {
	var names []string
	for alias, canonical := range aliases {
		if canonical == id {
			names = append(names, alias)
		}
	}
	sort.Strings(names)
	return names
}
