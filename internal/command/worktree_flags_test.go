package command

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestWorktreeFlagsOnRun checks the two flags reach the runner's flag set,
// with their values.
func TestWorktreeFlagsOnRun(t *testing.T) {
	for _, test := range []struct {
		args     []string
		worktree string
		base     string
	}{
		{[]string{"--worktree", "feature/x"}, "feature/x", ""},
		{[]string{"--worktree=feature/x"}, "feature/x", ""},
		{[]string{"--worktree", "feature/x", "--worktree-base", "main"}, "feature/x", "main"},
		{[]string{"--worktree-base", "main", "--worktree", "feature/x"}, "feature/x", "main"},
	} {
		runner := &Runner{ErrOut: &bytes.Buffer{}}
		_, flags, err := runner.harnessFlagSet("codex", test.args)
		if err != nil {
			t.Errorf("%v: %v", test.args, err)
			continue
		}
		if flags.worktree != test.worktree || flags.base != test.base {
			t.Errorf("%v: worktree = %q, base = %q; want %q, %q", test.args, flags.worktree, flags.base, test.worktree, test.base)
		}
	}
}

// TestWorktreeFlagsBeforeHarnessAliasKeepTheirOwnedValues checks the alias
// normalizer hands the two flags to the wrapper, and leaves them to the agent
// after the separator.
func TestWorktreeFlagsBeforeHarnessAliasKeepTheirOwnedValues(t *testing.T) {
	got := normalizeHarnessAliasArgs([]string{"--worktree", "x", "--worktree-base=main", "exec", "--json"})
	want := []string{"--worktree", "x", "--worktree-base=main", "--", "exec", "--json"}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("normalized = %v, want %v", got, want)
	}
	got = normalizeHarnessAliasArgs([]string{"--", "--worktree", "x"})
	want = []string{"--", "--worktree", "x"}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("after the separator = %v, want %v", got, want)
	}
}

// TestWorktreeBaseWithoutWorktreeIsAnError checks --worktree-base alone.
func TestWorktreeBaseWithoutWorktreeIsAnError(t *testing.T) {
	runner, _, _ := newTestRunner(t, nil)
	err := runner.Run(context.Background(), []string{"run", "codex", "--worktree-base", "main"})
	if err == nil || !strings.Contains(err.Error(), "--worktree-base") {
		t.Errorf("err = %v, want an error naming --worktree-base", err)
	}
}

// TestWorktreeBaseForExistingWorktreeIsAnError checks --worktree-base for a
// name that is not a new worktree: the worktree already exists.
func TestWorktreeBaseForExistingWorktreeIsAnError(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)
	err := validateWorktreeFlags("here", "main", true)
	if err == nil || !strings.Contains(err.Error(), "--worktree-base") {
		t.Errorf("err = %v, want an error naming --worktree-base", err)
	}
}

// TestWorktreeFlagsRejectInvalidName checks the name of a new worktree.
func TestWorktreeFlagsRejectInvalidName(t *testing.T) {
	err := validateWorktreeFlags("bad name", "", false)
	if err == nil || !strings.Contains(err.Error(), "bad name") {
		t.Errorf("err = %v, want an error naming the invalid branch name", err)
	}
}
