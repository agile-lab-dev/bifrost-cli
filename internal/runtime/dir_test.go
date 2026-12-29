package runtime

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/maximhq/bifrost/cli/internal/harness"
)

// TestPrepareCommandRunsInDir checks that the launch runs the agent in the
// worktree, not in the directory bifrost was started from.
func TestPrepareCommandRunsInDir(t *testing.T) {
	dir := t.TempDir()
	spec := LaunchSpec{Harness: mustHarness(t, "codex"), BaseURL: "https://gw.example", Dir: dir}
	prepared, err := PrepareCommand(context.Background(), spec)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(prepared.Cleanup)
	if prepared.Cmd.Dir != dir {
		t.Errorf("Cmd.Dir = %q, want %q", prepared.Cmd.Dir, dir)
	}
}

// TestPrepareCommandWithoutDirKeepsCurrentDirectory checks that a launch
// without Dir behaves as before.
func TestPrepareCommandWithoutDirKeepsCurrentDirectory(t *testing.T) {
	spec := LaunchSpec{Harness: mustHarness(t, "codex"), BaseURL: "https://gw.example"}
	prepared, err := PrepareCommand(context.Background(), spec)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(prepared.Cleanup)
	if prepared.Cmd.Dir != "" {
		t.Errorf("Cmd.Dir = %q, want empty", prepared.Cmd.Dir)
	}
}

// TestClaudeLaunchReadsProjectSettingsFromDir checks that Claude's project
// settings are read from the worktree: the temporary settings file must leave
// out a user value the worktree's .claude/settings.json sets, and carry over
// one it does not set.
func TestClaudeLaunchReadsProjectSettingsFromDir(t *testing.T) {
	home, main, worktree := t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, ".claude"))
	t.Chdir(main)
	if err := os.MkdirAll(filepath.Join(worktree, ".claude"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(worktree, ".claude", "settings.json"),
		[]byte(`{"hooks": {"SessionStart": []}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	_, got := launchClaude(t, filepath.Join(home, ".claude"), LaunchSpec{VirtualKey: "launch-vk", Dir: worktree})
	if got.Hooks["SessionStart"] != nil {
		t.Errorf("user hooks would override the worktree's settings: %#v", got)
	}
	if got.Env["MINE"] != "keep" {
		t.Errorf("env = %v, want the user's own setting carried over", got.Env)
	}
}

// mustHarness returns a harness by id.
func mustHarness(t *testing.T, id string) harness.Harness {
	t.Helper()
	h, ok := harness.Get(id)
	if !ok {
		t.Fatalf("harness %q not found", id)
	}
	return h
}
