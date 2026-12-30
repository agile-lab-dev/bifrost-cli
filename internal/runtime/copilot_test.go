package runtime

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/maximhq/bifrost/cli/internal/config"
	"github.com/maximhq/bifrost/cli/internal/harness"
	"github.com/maximhq/bifrost/cli/internal/testenv"
)

type copilotConfig struct {
	Providers []struct {
		Name, Type, BaseURL, APIKey, APIKeyCommand string
		Headers                                    map[string]string
	}
	Models []struct {
		ID, Provider string
		Capabilities struct {
			Supports struct {
				Efforts []string `json:"reasoning_effort"`
			}
		}
	}
}

const copilotUserProviders = `{"providers":[{"name":"other","baseUrl":"http://other"}],"models":[{"id":"m","provider":"other"}]}`

// copilotSpec isolates a Copilot home holding a user's providers.json.
func copilotSpec(t *testing.T) (LaunchSpec, string) {
	t.Helper()
	home := t.TempDir()
	testenv.SetHome(t, home)
	source := filepath.Join(home, ".copilot", "providers.json")
	if err := os.MkdirAll(filepath.Dir(source), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(source, []byte(copilotUserProviders), 0o600); err != nil {
		t.Fatal(err)
	}
	agent, ok := harness.Get("copilot")
	if !ok {
		t.Fatal("copilot is not registered")
	}
	return LaunchSpec{
		Harness: agent, Context: "test", BaseURL: "https://gw.example", VirtualKey: "sk-bf-vk", Model: "openai/gpt-5", Args: []string{"-p", "ping"},
		Models: func(string) []harness.Model {
			return []harness.Model{{ID: "anthropic/claude-x", ContextWindow: 9, MaxOutput: 3, Efforts: []string{"low", "high"}}, {ID: "openai/gpt-5"}}
		},
	}, source
}

// helperCommand is the credential command a launch must save.
func helperCommand(t *testing.T, contextID, baseURL string) string {
	t.Helper()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return BuildCommandString(AuthCommand(executable, contextID, baseURL)...)
}

// prepareCopilot returns the prepared command and the providers file it names.
func prepareCopilot(t *testing.T, spec LaunchSpec) (*PreparedCmd, string, []byte, copilotConfig) {
	t.Helper()
	prepared, err := PrepareCommand(context.Background(), spec)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(prepared.Cleanup)
	var path string
	for _, entry := range prepared.Cmd.Env {
		if value, ok := strings.CutPrefix(entry, "COPILOT_PROVIDERS_CONFIG="); ok {
			path = value
		}
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var parsed copilotConfig
	if err := json.Unmarshal(body, &parsed); err != nil {
		t.Fatal(err)
	}
	return prepared, path, body, parsed
}

func TestCopilotLaunch(t *testing.T) {
	spec, source := copilotSpec(t)
	prepared, path, _, parsed := prepareCopilot(t, spec)

	if want := []string{"copilot", "--model", "bifrost/openai/gpt-5", "-p", "ping"}; !slices.Equal(prepared.Cmd.Args, want) {
		t.Errorf("args = %v", prepared.Cmd.Args)
	}
	info, err := os.Stat(path)
	if err != nil || (runtime.GOOS != "windows" && info.Mode().Perm() != 0o600) {
		t.Errorf("mode: %v, %v", info, err)
	}
	if len(parsed.Providers) != 2 || parsed.Providers[0].Name != "other" || parsed.Providers[1].Name != "bifrost" ||
		parsed.Providers[1].APIKey != "" || parsed.Providers[1].APIKeyCommand != helperCommand(t, "test", "https://gw.example") || parsed.Providers[1].Type != "openai" || parsed.Providers[1].BaseURL != "https://gw.example/openai/v1" {
		t.Errorf("providers = %+v", parsed.Providers)
	}
	if len(parsed.Models) != 3 || !slices.Equal(parsed.Models[1].Capabilities.Supports.Efforts, []string{"low", "high"}) {
		t.Errorf("models = %+v", parsed.Models)
	}
	if body, _ := os.ReadFile(source); string(body) != copilotUserProviders {
		t.Errorf("user file changed: %s", body)
	}
	prepared.Cleanup()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("temporary file left: %v", err)
	}
}

func TestCopilotLaunchDropsInheritedProviderVariables(t *testing.T) {
	spec, _ := copilotSpec(t)
	for _, name := range []string{"COPILOT_PROVIDER_API_KEY", "COPILOT_PROVIDER_BEARER_TOKEN", "COPILOT_PROVIDER_BASE_URL"} {
		t.Setenv(name, "inherited")
	}
	prepared, _, _, _ := prepareCopilot(t, spec)
	for _, entry := range prepared.Cmd.Env {
		if strings.HasPrefix(entry, "COPILOT_PROVIDER_") {
			t.Errorf("inherited %s", entry)
		}
	}
}

func TestCopilotLaunchStoresNoCredential(t *testing.T) {
	for name, credential := range map[string]struct{ context, virtualKey, agentToken string }{
		"virtual key":    {"test", "sk-bf-vk", ""},
		"session":        {"test", "", "sso-token"},
		"both":           {"test", "sk-bf-vk", "sso-token"},
		"ad hoc gateway": {"", "sk-bf-vk", ""},
	} {
		t.Run(name, func(t *testing.T) {
			spec, _ := copilotSpec(t)
			spec.Context, spec.VirtualKey, spec.AgentToken = credential.context, credential.virtualKey, credential.agentToken
			prepared, _, body, parsed := prepareCopilot(t, spec)
			provider := parsed.Providers[1]
			if provider.APIKeyCommand != helperCommand(t, credential.context, spec.BaseURL) || provider.APIKey != "" {
				t.Errorf("provider = %+v", provider)
			}
			if strings.Contains(string(body), "sso-token") || strings.Contains(string(body), "sk-bf-vk") {
				t.Errorf("file holds a credential: %s", body)
			}
			if slices.Contains(prepared.Cmd.Args, "--settings") {
				t.Errorf("args = %v", prepared.Cmd.Args)
			}
		})
	}
}

func TestCopilotLaunchWithoutCredential(t *testing.T) {
	spec, _ := copilotSpec(t)
	spec.VirtualKey = ""
	_, _, _, parsed := prepareCopilot(t, spec)
	if provider := parsed.Providers[1]; provider.APIKey != "" || provider.APIKeyCommand != "" {
		t.Errorf("provider = %+v", provider)
	}
}

func TestCopilotLaunchProject(t *testing.T) {
	spec, source := copilotSpec(t)
	if err := os.WriteFile(source, []byte(`{"providers":[{"name":"bifrost","baseUrl":"https://gw.example/openai/v1","headers":{"X-Bf-Project-Name":"old","x-a":"b"}}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	spec.Project = config.Project{ID: "p1"}
	_, _, _, parsed := prepareCopilot(t, spec)
	headers := parsed.Providers[0].Headers
	if len(headers) != 2 || headers["x-bf-project-id"] != "p1" || headers["x-a"] != "b" {
		t.Errorf("headers = %v", headers)
	}
}

func TestCopilotLaunchNeedsModel(t *testing.T) {
	spec, _ := copilotSpec(t)
	spec.Model = ""
	if _, err := PrepareCommand(context.Background(), spec); err == nil || !strings.Contains(err.Error(), "--model") {
		t.Errorf("err = %v", err)
	}
}

func TestCopilotLaunchUsesSavedModel(t *testing.T) {
	spec, source := copilotSpec(t)
	spec.Model, spec.Args = "", nil
	t.Setenv("COPILOT_MODEL", "gpt-inherited")
	settings := filepath.Join(filepath.Dir(source), "settings.json")
	if err := os.WriteFile(settings, []byte("// c\n"+`{"model":"bifrost/openai/gpt-5"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	prepared, _, _, _ := prepareCopilot(t, spec)
	if len(prepared.Cmd.Args) != 1 {
		t.Errorf("args = %v", prepared.Cmd.Args)
	}
	if !slices.Contains(prepared.Cmd.Environ(), "COPILOT_MODEL=bifrost/openai/gpt-5") {
		t.Error("an inherited COPILOT_MODEL wins over the saved gateway model")
	}
}

func TestCopilotLaunchDropsAnotherGatewaysHeaders(t *testing.T) {
	spec, source := copilotSpec(t)
	other := `{"providers":[{"name":"bifrost","baseUrl":"https://other.example/openai/v1","headers":{"x-bf-project-id":"p1","x-a":"b"}}]}`
	if err := os.WriteFile(source, []byte(other), 0o600); err != nil {
		t.Fatal(err)
	}
	_, _, _, parsed := prepareCopilot(t, spec)
	if headers := parsed.Providers[0].Headers; len(headers) != 0 {
		t.Errorf("headers = %v", headers)
	}
}

func TestCopilotLaunchPrefixedModel(t *testing.T) {
	spec, _ := copilotSpec(t)
	spec.Model = "bifrost/openai/gpt-5"
	prepared, _, _, parsed := prepareCopilot(t, spec)
	if want := []string{"copilot", "--model", "bifrost/openai/gpt-5", "-p", "ping"}; !slices.Equal(prepared.Cmd.Args, want) {
		t.Errorf("args = %v", prepared.Cmd.Args)
	}
	if len(parsed.Models) != 3 {
		t.Errorf("models = %+v", parsed.Models)
	}
}

func TestCopilotLaunchMalformedFile(t *testing.T) {
	for name, body := range map[string]string{"providers.json": `{"providers":{}}`, "settings.json": `{`} {
		spec, source := copilotSpec(t)
		if err := os.WriteFile(filepath.Join(filepath.Dir(source), name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := PrepareCommand(context.Background(), spec); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}
