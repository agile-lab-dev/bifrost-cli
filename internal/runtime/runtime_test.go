package runtime

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/maximhq/bifrost/cli/internal/config"
	"github.com/maximhq/bifrost/cli/internal/envvar"
	"github.com/maximhq/bifrost/cli/internal/harness"
	"github.com/maximhq/bifrost/cli/internal/testenv"
)

func TestBuildEnvLeavesClaudeCredentialsEmpty(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", "provider-key-from-shell")
	t.Setenv("ANTHROPIC_AUTH_TOKEN", "stale-token-from-shell")
	claude, _ := harness.Get("claude")
	env, err := BuildEnv(LaunchSpec{
		Harness: claude, BaseURL: "https://gateway.example", AgentToken: "ck-bf-agent-current", Context: "engineering",
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := environmentValue(env, "ANTHROPIC_AUTH_TOKEN"); got != "" {
		t.Fatalf("ANTHROPIC_AUTH_TOKEN = %q, want empty", got)
	}
	if got := environmentValue(env, "ANTHROPIC_API_KEY"); got != "" {
		t.Fatalf("ANTHROPIC_API_KEY = %q, want empty", got)
	}
	if got := environmentValue(env, "BIFROST_CONTEXT"); got != "engineering" {
		t.Fatalf("BIFROST_CONTEXT = %q", got)
	}
}

func TestPrepareCommandUsesTemporaryClaudeTokenHelper(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", "provider-key-from-shell")
	t.Setenv("ANTHROPIC_AUTH_TOKEN", "stale-token-from-shell")
	claude, _ := harness.Get("claude")
	prepared, err := PrepareCommand(context.Background(), LaunchSpec{
		Harness: claude, BaseURL: "https://gateway.example", Context: "work", AgentToken: "ck-bf-agent-current",
	})
	if err != nil {
		t.Fatal(err)
	}
	if prepared.Cleanup == nil {
		t.Fatal("expected temporary settings cleanup")
	}
	settingsPath := argumentValue(prepared.Cmd.Args, "--settings")
	if settingsPath == "" {
		t.Fatalf("command args = %#v", prepared.Cmd.Args)
	}
	body, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(body), "ck-bf-agent-current") {
		t.Fatalf("temporary settings contain the agent token: %s", body)
	}
	var settings claudeSettings
	if err := json.Unmarshal(body, &settings); err != nil {
		t.Fatal(err)
	}
	if got := *settings.APIKeyHelper; got != helperCommand(t, "work", "https://gateway.example") {
		t.Fatalf("apiKeyHelper = %q", got)
	}
	if got := environmentValue(prepared.Cmd.Env, "ANTHROPIC_AUTH_TOKEN"); got != "" {
		t.Fatalf("static ANTHROPIC_AUTH_TOKEN leaked alongside helper: %q", got)
	}
	settingsDir := filepath.Dir(settingsPath)
	prepared.Cleanup()
	if _, err := os.Stat(settingsDir); !os.IsNotExist(err) {
		t.Fatalf("temporary settings directory still exists: %v", err)
	}
}

func TestPrepareCommandDeduplicatesPreLaunchEnvironment(t *testing.T) {
	t.Setenv("BIFROST_TEST_ENV", "inherited")
	agent := harness.Harness{
		ID: "test", Label: "Test", Binary: "test-agent", BasePath: "/openai", BaseURLEnv: "TEST_BASE_URL",
		PreLaunch: func(_, _, _ string, _ harness.ModelLookup) ([]string, func(), error) {
			return []string{"BIFROST_TEST_ENV=override"}, nil, nil
		},
	}
	prepared, err := PrepareCommand(context.Background(), LaunchSpec{Harness: agent, BaseURL: "https://gateway.example"})
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, entry := range prepared.Cmd.Env {
		if strings.HasPrefix(strings.ToLower(entry), "bifrost_test_env=") {
			count++
			if entry != "BIFROST_TEST_ENV=override" {
				t.Fatalf("environment entry = %q", entry)
			}
		}
	}
	if count != 1 {
		t.Fatalf("BIFROST_TEST_ENV entries = %d, want 1", count)
	}
}

func environmentValue(env []string, name string) string {
	prefix := strings.ToLower(name) + "="
	for _, entry := range env {
		if strings.HasPrefix(strings.ToLower(entry), prefix) {
			return entry[len(prefix):]
		}
	}
	return ""
}

func argumentValue(arguments []string, name string) string {
	for index := range arguments {
		if arguments[index] == name && index+1 < len(arguments) {
			return arguments[index+1]
		}
	}
	return ""
}

// TestProjectLaunchIsolation keeps concurrent sessions and SSO helper settings independent.
func TestProjectLaunchIsolation(t *testing.T) {
	home := t.TempDir()
	testenv.SetHome(t, home)
	t.Chdir(home)
	t.Setenv("ANTHROPIC_CUSTOM_HEADERS", "X-Trace: keep\nx-BF-project-ID: stale\nx-bf-project-name: stale-name")
	agent, _ := harness.Get("claude")
	var paths []string
	for _, project := range []string{"alpha", "beta"} {
		prepared, err := PrepareCommand(context.Background(), LaunchSpec{Harness: agent, BaseURL: "https://gateway.example/prefix", Project: config.Project{Name: project}, VirtualKey: "launch-vk"})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(prepared.Cleanup)
		path := argumentValue(prepared.Cmd.Args, "--settings")
		paths = append(paths, path)
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var settings struct {
			APIKeyHelper string            `json:"apiKeyHelper"`
			Env          map[string]string `json:"env"`
		}
		if err := json.Unmarshal(body, &settings); err != nil {
			t.Fatal(err)
		}
		want := "X-Trace: keep\nx-bf-project-name: " + project
		if settings.Env["ANTHROPIC_CUSTOM_HEADERS"] != want || environmentValue(prepared.Cmd.Env, "ANTHROPIC_CUSTOM_HEADERS") != want {
			t.Fatalf("wrong headers: %s", body)
		}
		if settings.APIKeyHelper != helperCommand(t, "", "https://gateway.example/prefix") {
			t.Fatal("lost helper")
		}
	}
	if paths[0] == paths[1] {
		t.Fatal("sessions share settings")
	}
	if _, err := os.Stat(filepath.Join(home, ".claude", "settings.json")); !os.IsNotExist(err) {
		t.Fatal("modified native settings")
	}
}

// TestProjectLaunchNativeFiles validates the actual child config for each supported adapter.
func TestProjectLaunchNativeFiles(t *testing.T) {
	home := t.TempDir()
	testenv.SetHome(t, home)
	t.Setenv("CODEX_HOME", filepath.Join(home, "codex"))
	t.Setenv("PI_CODING_AGENT_DIR", filepath.Join(home, "pi"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "xdg"))
	for _, id := range []string{"codex", "opencode", "pi"} {
		t.Run(id, func(t *testing.T) {
			agent, _ := harness.Get(id)
			prepared, err := PrepareCommand(context.Background(), LaunchSpec{Harness: agent, BaseURL: "https://gateway.example", VirtualKey: "sk-bf-test", Model: "test/model", Project: config.Project{ID: "project-one"}})
			if err != nil {
				t.Fatal(err)
			}
			defer prepared.Cleanup()
			var path string
			switch id {
			case "codex":
				path = filepath.Join(environmentValue(prepared.Cmd.Env, "CODEX_HOME"), "config.toml")
			case "opencode":
				path = environmentValue(prepared.Cmd.Env, "OPENCODE_CONFIG")
			case "pi":
				path = filepath.Join(environmentValue(prepared.Cmd.Env, "PI_CODING_AGENT_DIR"), "models.json")
			}
			body, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(body), "x-bf-project-id") || !strings.Contains(string(body), "project-one") {
				t.Fatalf("missing header: %s", body)
			}
		})
	}
}

// Codex gets the credential command in its temporary file, and no credential.
func TestCodexLaunchStoresNoCredential(t *testing.T) {
	for name, test := range map[string]struct {
		token, key string
		command    bool
	}{
		"session":     {token: "ck-bf-agent-secret", command: true},
		"virtual key": {key: "sk-bf-secret", command: true},
		"none":        {},
	} {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			testenv.SetHome(t, home)
			t.Setenv("CODEX_HOME", home)
			t.Setenv("OPENAI_API_KEY", "sk-exported")
			old := "[model_providers.bifrost.auth]\ncommand = \"stale-helper\"\n[model_providers.bifrost.auth.env]\nA = \"stale-env\"\n"
			if err := os.WriteFile(filepath.Join(home, "config.toml"), []byte(old), 0o600); err != nil {
				t.Fatal(err)
			}
			agent, _ := harness.Get("codex")
			prepared, err := PrepareCommand(context.Background(), LaunchSpec{
				Harness: agent, BaseURL: "https://gateway.example", Context: "test",
				AgentToken: test.token, VirtualKey: test.key, Project: config.Project{ID: "p1"},
			})
			if err != nil {
				t.Fatal(err)
			}
			defer prepared.Cleanup()
			body, err := os.ReadFile(filepath.Join(environmentValue(prepared.Cmd.Env, "CODEX_HOME"), "config.toml"))
			if err != nil {
				t.Fatal(err)
			}
			got := string(body)
			auth := strings.Contains(got, `args = ["--context=test", "--base-url=https://gateway.example", "auth", "print-token", "--allow-virtual-key"]`)
			if auth != test.command || strings.Contains(got, "[model_providers.bifrost.auth]") != test.command {
				t.Fatalf("auth table = %v:\n%s", auth, got)
			}
			if strings.Count(got, "[model_providers.bifrost.auth]") > 1 {
				t.Fatalf("want one auth table:\n%s", got)
			}
			if !strings.Contains(got, `"x-bf-project-id" = "p1"`) {
				t.Fatalf("missing header:\n%s", got)
			}
			for _, unwanted := range []string{"stale", "env_key", "experimental_bearer_token", "secret", "sk-exported"} {
				if strings.Contains(got, unwanted) {
					t.Fatalf("config holds %q:\n%s", unwanted, got)
				}
			}
			if value := environmentValue(prepared.Cmd.Env, "OPENAI_API_KEY"); value != "" {
				t.Fatalf("OPENAI_API_KEY = %q", value)
			}
		})
	}
}

// OpenCode gets the credential command in its temporary file, and no credential.
func TestOpenCodeLaunchStoresNoCredential(t *testing.T) {
	for name, test := range map[string]struct{ token, key string }{
		"session":     {token: "ck-bf-agent-secret"},
		"virtual key": {key: "sk-bf-secret"},
	} {
		t.Run(name, func(t *testing.T) {
			testenv.SetHome(t, t.TempDir())
			t.Setenv("OPENAI_API_KEY", "sk-exported")
			agent, _ := harness.Get("opencode")
			prepared, err := PrepareCommand(context.Background(), LaunchSpec{
				Harness: agent, BaseURL: "https://gateway.example", Context: "test", Model: "p/m",
				AgentToken: test.token, VirtualKey: test.key, Project: config.Project{ID: "p1"},
			})
			if err != nil {
				t.Fatal(err)
			}
			defer prepared.Cleanup()
			body, err := os.ReadFile(environmentValue(prepared.Cmd.Env, "OPENCODE_CONFIG"))
			if err != nil {
				t.Fatal(err)
			}
			got := string(body)
			for _, want := range []string{`"--base-url=https://gateway.example"`, `"--format=json"`, `Bearer {identity:bifrost}`, `"x-bf-project-id": "p1"`} {
				if !strings.Contains(got, want) {
					t.Fatalf("config lacks %q:\n%s", want, got)
				}
			}
			if strings.Contains(got, "secret") || strings.Contains(got, "apiKey") {
				t.Fatalf("config holds a credential:\n%s", got)
			}
			if value := environmentValue(prepared.Cmd.Env, "OPENAI_API_KEY"); value != "" {
				t.Fatalf("OPENAI_API_KEY = %q", value)
			}
			if !reflect.DeepEqual(prepared.Cmd.Args[1:], []string{"--standalone"}) {
				t.Fatalf("args = %v", prepared.Cmd.Args)
			}
		})
	}
}

// TestProjectLaunchRejectsConflictingOverrides leaves native files untouched on unsupported overrides.
func TestProjectLaunchRejectsConflictingOverrides(t *testing.T) {
	for _, id := range []string{"claude", "opencode"} {
		t.Run(id, func(t *testing.T) {
			home := t.TempDir()
			testenv.SetHome(t, home)
			sentinel := filepath.Join(home, "config.json")
			if err := os.WriteFile(sentinel, []byte(`{"keep":true}`), 0o600); err != nil {
				t.Fatal(err)
			}
			t.Setenv("OPENCODE_CONFIG", sentinel)
			agent, _ := harness.Get(id)
			spec := LaunchSpec{Harness: agent, BaseURL: "https://gateway.example", Project: config.Project{ID: "p"}}
			if id == "claude" {
				spec.Args = []string{"--settings", "custom.json"}
			}
			if _, err := PrepareCommand(context.Background(), spec); err == nil {
				t.Fatalf("accepted conflicting %s launch", id)
			}
			body, err := os.ReadFile(sentinel)
			if err != nil || string(body) != `{"keep":true}` {
				t.Fatalf("modified native config: %s (%v)", body, err)
			}
		})
	}
}

// TestPrepareCommandPassesModelsToPreLaunch verifies the hook gets the spec's lookup.
func TestPrepareCommandPassesModelsToPreLaunch(t *testing.T) {
	var got []harness.Model
	agent := harness.Harness{
		ID: "test", Label: "Test", Binary: "test-agent", BasePath: "/openai", BaseURLEnv: "TEST_BASE_URL",
		PreLaunch: func(_, _, _ string, models harness.ModelLookup) ([]string, func(), error) {
			got = models("p/m")
			return nil, nil, nil
		},
	}
	want := []harness.Model{{ID: "p/m"}}
	spec := LaunchSpec{Harness: agent, BaseURL: "https://gateway.example", Models: func(string) []harness.Model { return want }}
	if _, err := PrepareCommand(context.Background(), spec); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("models = %+v, want %+v", got, want)
	}
}

// The credential command reads these variables before the keyring, so one that
// the launch did not select must not reach it.
func TestBuildEnvDropsCredentialsTheLaunchDidNotSelect(t *testing.T) {
	claude, _ := harness.Get("claude")
	for name, test := range map[string]struct{ exported, selected, want string }{
		"another":      {"sk-bf-other", "sk-bf-chosen", ""},
		"none chosen":  {"sk-bf-other", "", ""},
		"the selected": {"sk-bf-chosen", "sk-bf-chosen", "sk-bf-chosen"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(envvar.VirtualKey, test.exported)
			t.Setenv(envvar.AgentToken, test.exported)
			env, err := BuildEnv(LaunchSpec{Harness: claude, BaseURL: "https://gateway.example", VirtualKey: test.selected, AgentToken: test.selected})
			if err != nil {
				t.Fatal(err)
			}
			for _, variable := range []string{envvar.VirtualKey, envvar.AgentToken} {
				if got := environmentValue(env, variable); got != test.want {
					t.Errorf("%s = %q, want %q", variable, got, test.want)
				}
			}
		})
	}
}

func TestBannerDropsUserInfo(t *testing.T) {
	codex, _ := harness.Get("codex")
	for _, baseURL := range []string{"https://canary:canary@gateway.example", "canary:canary@gateway.example"} {
		banner := renderBanner(LaunchSpec{Harness: codex, BaseURL: baseURL})
		if strings.Contains(banner, "canary") || !strings.Contains(banner, "gateway.example") {
			t.Errorf("banner for %q = %q", baseURL, banner)
		}
	}
}

// A launch without a project, inside a session that has one, does not inherit it.
func TestANestedLaunchWithoutAProjectHasNone(t *testing.T) {
	for _, test := range []struct{ name, session, headers, want string }{
		{"only the project", "1", "x-bf-project-id: outer", ""},
		{"other headers stay", "1", "X-Trace: keep\nx-bf-project-id: outer", "X-Trace: keep"},
		{"the user's own, not nested", "", "x-bf-project-id: mine", "x-bf-project-id: mine"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv(envvar.Session, test.session)
			t.Setenv("ANTHROPIC_CUSTOM_HEADERS", test.headers)
			agent, _ := harness.Get("claude")

			prepared, err := PrepareCommand(context.Background(), LaunchSpec{Harness: agent, BaseURL: "https://gateway.example", VirtualKey: "vk"})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(prepared.Cleanup)

			if got := environmentValue(prepared.Cmd.Env, "ANTHROPIC_CUSTOM_HEADERS"); got != test.want {
				t.Errorf("headers = %q, want %q", got, test.want)
			}
		})
	}
}
