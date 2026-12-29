package app

import (
	"path/filepath"
	"testing"

	"github.com/maximhq/bifrost/cli/internal/ui/tui"
)

// TestRunWorktreeFlagAnswersTheFlowInAdvance checks --worktree reaches the
// chooser as the chosen worktree, and the agent starts in it.
func TestRunWorktreeFlagAnswersTheFlowInAdvance(t *testing.T) {
	f := newRunFixture(t, Options{Worktree: "feature/x"})
	f.writeConfig(`{"base_url":"https://gw.example","default_harness":"codex","default_model":"p/m"}`)
	flow := &worktreeFlow{base: "origin/main"}
	f.withWorktreeFlow(flow)
	f.install("codex")
	worktreeDir := filepath.Join(t.TempDir(), "feature-x")
	flow.existing["feature/x"] = worktreeDir
	f.choosers = []chooserStep{pick(choice{})}

	f.run()

	if got := f.configs[0].Saved.Worktree; got != "feature/x" {
		t.Errorf("chooser worktree = %q, want feature/x", got)
	}
	if len(f.specs) != 1 || f.specs[0].Dir != worktreeDir {
		t.Fatalf("specs = %+v, want one in %s", f.specs, worktreeDir)
	}
}

// TestRunWorktreeFlagWithoutAnswerStartsInTheWorktree checks the chooser is
// not asked for the worktree screen when --worktree answered it.
func TestRunWorktreeFlagWithoutAnswerStartsInTheWorktree(t *testing.T) {
	f := newRunFixture(t, Options{Worktree: "feature/x"})
	f.writeConfig(`{"base_url":"https://gw.example","default_harness":"codex","default_model":"p/m"}`)
	flow := &worktreeFlow{base: "origin/main"}
	f.withWorktreeFlow(flow)
	f.install("codex")
	worktreeDir := filepath.Join(t.TempDir(), "feature-x")
	flow.existing["feature/x"] = worktreeDir
	f.choosers = []chooserStep{func(cfg tui.ChooserConfig) (tui.ChooserResult, error) {
		if cfg.Saved.Worktree != "feature/x" {
			t.Errorf("chooser worktree choice = %q", cfg.Saved.Worktree)
		}
		return tui.ChooserResult{Exit: tui.ExitLaunch}, nil
	}}

	f.run()

	if len(f.specs) != 1 || f.specs[0].Dir != worktreeDir {
		t.Fatalf("specs = %+v, want one in %s", f.specs, worktreeDir)
	}
}
