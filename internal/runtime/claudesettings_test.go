package runtime

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/maximhq/bifrost/cli/internal/harness"
	"github.com/maximhq/bifrost/cli/internal/testenv"
)

// claudeSavedFixture is what a configure of another gateway leaves behind,
// next to settings of the user's own.
const claudeSavedFixture = `{
  "apiKeyHelper": "saved-helper",
  "cleanupPeriodDays": 12345678901234567,
  "hooks": {"SessionStart": []},
  "env": {"ANTHROPIC_BASE_URL": "https://saved.example", "ANTHROPIC_AUTH_TOKEN": "saved-vk",
    "ANTHROPIC_API_KEY": "saved-key", "ANTHROPIC_MODEL": "saved/model", "MINE": "keep"}
}`

type claudeSettings struct {
	APIKeyHelper      *string           `json:"apiKeyHelper"`
	CleanupPeriodDays json.Number       `json:"cleanupPeriodDays"`
	Hooks             map[string]any    `json:"hooks"`
	Env               map[string]string `json:"env"`
	Theme             string            `json:"theme"`
}

// launchClaude prepares a launch over the saved settings in configDir and
// returns the command arguments and the temporary settings.
func launchClaude(t *testing.T, configDir string, spec LaunchSpec) ([]string, claudeSettings) {
	t.Helper()
	if err := os.MkdirAll(configDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(configDir, "settings.json"), []byte(claudeSavedFixture), 0o600); err != nil {
		t.Fatal(err)
	}
	spec.Harness, _ = harness.Get("claude")
	spec.BaseURL = "https://launch.example"
	prepared, err := PrepareCommand(context.Background(), spec)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(prepared.Cleanup)
	body, err := os.ReadFile(argumentValue(prepared.Cmd.Args, "--settings"))
	if err != nil {
		t.Fatal(err)
	}
	var settings claudeSettings
	if err := json.Unmarshal(body, &settings); err != nil {
		t.Fatal(err)
	}
	return prepared.Cmd.Args, settings
}

func checkLaunchSettings(t *testing.T, got claudeSettings, helper string, env map[string]string) {
	t.Helper()
	if got.APIKeyHelper == nil || *got.APIKeyHelper != helper {
		t.Errorf("apiKeyHelper = %v, want %q", got.APIKeyHelper, helper)
	}
	for name, want := range env {
		if value, ok := got.Env[name]; !ok || value != want {
			t.Errorf("env %s = %q (present %v), want %q", name, value, ok, want)
		}
	}
	if got.Env["MINE"] != "keep" || got.Hooks["SessionStart"] == nil || got.CleanupPeriodDays != "12345678901234567" {
		t.Errorf("lost the user's own settings: %#v", got)
	}
}

func TestClaudeLaunchWithVirtualKeyOverridesSavedGateway(t *testing.T) {
	home := t.TempDir()
	testenv.SetHome(t, home)
	_, got := launchClaude(t, filepath.Join(home, ".claude"), LaunchSpec{VirtualKey: "launch-vk"})
	checkLaunchSettings(t, got, helperCommand(t, "", "https://launch.example"), map[string]string{
		"ANTHROPIC_BASE_URL": "https://launch.example/anthropic", "ANTHROPIC_AUTH_TOKEN": "",
		"ANTHROPIC_API_KEY": "", "ANTHROPIC_MODEL": "saved/model",
	})
}

func TestClaudeLaunchWithSSOOverridesSavedCredentials(t *testing.T) {
	home := t.TempDir()
	testenv.SetHome(t, home)
	_, got := launchClaude(t, filepath.Join(home, ".claude"), LaunchSpec{
		AgentToken: "ck-bf-agent-current", Model: "launch/model",
	})
	checkLaunchSettings(t, got, helperCommand(t, "", "https://launch.example"), map[string]string{
		"ANTHROPIC_AUTH_TOKEN": "", "ANTHROPIC_API_KEY": "", "ANTHROPIC_MODEL": "launch/model",
		"ANTHROPIC_DEFAULT_OPUS_MODEL": "launch/model",
	})
}

func TestClaudeLaunchMergesUserSettingsFlag(t *testing.T) {
	const mine = `{"theme": "dark", "env": {"ANTHROPIC_AUTH_TOKEN": "mine", "EXTRA": "yes"}}`
	file := filepath.Join(t.TempDir(), "mine.json")
	if err := os.WriteFile(file, []byte(mine), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, flag := range map[string][]string{
		"file": {"--settings", file}, "inline": {"--settings=" + mine},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("CLAUDE_CONFIG_DIR", dir)
			args, got := launchClaude(t, dir, LaunchSpec{VirtualKey: "launch-vk", Args: append([]string{"mcp", "list"}, flag...)})
			checkLaunchSettings(t, got, helperCommand(t, "", "https://launch.example"), map[string]string{"ANTHROPIC_AUTH_TOKEN": "", "EXTRA": "yes"})
			if got.Theme != "dark" {
				t.Errorf("theme = %q", got.Theme)
			}
			// Claude rejects --settings after a subcommand.
			if len(args) != 5 || args[1] != "--settings" || !slices.Equal(args[3:], []string{"mcp", "list"}) {
				t.Errorf("args = %q", args)
			}
		})
	}
}

// Claude ranks --settings above project settings, so the carried-over user
// values leave out what the project sets.
func TestClaudeLaunchKeepsProjectSettingsOnTop(t *testing.T) {
	home, project := t.TempDir(), t.TempDir()
	testenv.SetHome(t, home)
	t.Chdir(project)
	if err := os.MkdirAll(filepath.Join(project, ".claude"), 0o700); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"settings.json":       `{"hooks": {"SessionStart": []}, "env": {"ANTHROPIC_BASE_URL": "https://project.example"}}`,
		"settings.local.json": `{"cleanupPeriodDays": 1}`,
	} {
		if err := os.WriteFile(filepath.Join(project, ".claude", name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	_, got := launchClaude(t, filepath.Join(home, ".claude"), LaunchSpec{VirtualKey: "launch-vk"})
	if got.Hooks["SessionStart"] != nil || got.CleanupPeriodDays != "" {
		t.Errorf("user values would override the project: %#v", got)
	}
	if got.Env["MINE"] != "keep" || got.Env["ANTHROPIC_BASE_URL"] != "https://launch.example/anthropic" {
		t.Errorf("env = %v", got.Env)
	}
}

// Claude reads settings.local.json from parent directories too.
func TestClaudeLaunchKeepsParentLocalSettingsOnTop(t *testing.T) {
	home, project := t.TempDir(), t.TempDir()
	testenv.SetHome(t, home)
	sub := filepath.Join(project, "sub")
	for _, dir := range []string{sub, filepath.Join(project, ".claude")} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	local := filepath.Join(project, ".claude", "settings.local.json")
	if err := os.WriteFile(local, []byte(`{"env": {"MINE": "local"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(sub)
	_, got := launchClaude(t, filepath.Join(home, ".claude"), LaunchSpec{VirtualKey: "launch-vk"})
	if value, ok := got.Env["MINE"]; ok {
		t.Errorf("MINE = %q would override the project", value)
	}
}

func TestClaudeLaunchHonoursSettingSources(t *testing.T) {
	for name, args := range map[string][]string{
		"separate": {"--setting-sources", "project,local"}, "inline": {"--setting-sources=project"},
	} {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			testenv.SetHome(t, home)
			_, got := launchClaude(t, filepath.Join(home, ".claude"), LaunchSpec{VirtualKey: "launch-vk", Args: args})
			if got.Hooks != nil || got.Env["MINE"] != "" || *got.APIKeyHelper != helperCommand(t, "", "https://launch.example") {
				t.Errorf("settings = %#v", got)
			}
		})
	}
}

func TestClaudeLaunchReadsSettingsFlagWithBOM(t *testing.T) {
	testenv.SetHome(t, t.TempDir())
	dir := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", dir)
	_, got := launchClaude(t, dir, LaunchSpec{Args: []string{"--settings", writeFile(t, "\ufeff{\"theme\": \"dark\"}")}})
	if got.Theme != "dark" {
		t.Errorf("theme = %q", got.Theme)
	}
}

func writeFile(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "mine.json")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}
