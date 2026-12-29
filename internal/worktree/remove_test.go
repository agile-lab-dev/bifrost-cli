package worktree

import (
	"os"
	"path/filepath"
	"testing"
)

// TestRemove checks a clean worktree goes and its branch stays, and one with
// untracked or modified files is refused and kept.
func TestRemove(t *testing.T) {
	r := newRepo(t)
	clean := filepath.Join(r.root, "clean")
	dirty := filepath.Join(r.root, "dirty")
	r.git("worktree", "add", "-b", "clean", clean, "main")
	r.git("worktree", "add", "-b", "dirty", dirty, "main")
	if err := os.WriteFile(filepath.Join(dirty, "new.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	inDir(t, r.path, func() {
		if err := Remove(clean); err != nil {
			t.Fatalf("Remove(clean) = %v", err)
		}
		if _, err := os.Stat(clean); !os.IsNotExist(err) {
			t.Errorf("the clean worktree is still there: %v", err)
		}
		if !BranchExists("clean") {
			t.Error("Remove deleted the branch")
		}
		if err := Remove(dirty); err == nil {
			t.Error("Remove(dirty) = nil, want git to refuse")
		}
		if _, err := os.Stat(filepath.Join(dirty, "new.txt")); err != nil {
			t.Errorf("the dirty worktree lost its file: %v", err)
		}
	})
}

// TestRemoveRefusesToLoseWork covers what git alone would delete: untracked
// files hidden by status.showUntrackedFiles, and a worktree nested inside.
func TestRemoveRefusesToLoseWork(t *testing.T) {
	r := newRepo(t)
	outer := filepath.Join(r.root, "outer")
	inner := filepath.Join(outer, ".worktrees", "inner")
	hidden := filepath.Join(r.root, "hidden")
	r.write(".git/info/exclude", ".worktrees/\n")
	r.git("worktree", "add", "-b", "outer", outer, "main")
	r.git("worktree", "add", "-b", "inner", inner, "main")
	r.git("worktree", "add", "-b", "hidden", hidden, "main")
	r.git("config", "status.showUntrackedFiles", "no")
	if err := os.WriteFile(filepath.Join(hidden, "new.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	inDir(t, r.path, func() {
		for _, path := range []string{outer, hidden} {
			if err := Remove(path); err == nil {
				t.Errorf("Remove(%s) = nil, want a refusal", filepath.Base(path))
			}
		}
		for _, path := range []string{inner, filepath.Join(hidden, "new.txt")} {
			if _, err := os.Stat(path); err != nil {
				t.Errorf("lost %s: %v", path, err)
			}
		}
	})
}
