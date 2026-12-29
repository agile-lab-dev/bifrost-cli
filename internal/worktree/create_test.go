package worktree

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestCreateFetchesTheRemoteBase checks a new worktree branches from the
// fetched state of the remote base, not from the stale local ref.
func TestCreateFetchesTheRemoteBase(t *testing.T) {
	r := newRepo(t).withOrigin()
	r.write("second.txt", "2\n")
	r.git("add", "second.txt")
	r.git("commit", "-m", "second")
	r.git("push", "origin", "main")
	stale := r.git("rev-parse", "main~1")
	r.git("update-ref", "refs/remotes/origin/main", stale)
	inDir(t, r.path, func() {
		if _, err := NewFlow().Create("new", "origin/main"); err != nil {
			t.Fatal(err)
		}
		if head := r.git("-C", ".worktrees/new", "rev-parse", "HEAD"); head == stale {
			t.Errorf("the worktree branches from the stale ref %s", stale)
		}
	})
}

// TestCreateFromALocalBaseNeedsNoFetch checks a local base creates without a
// fetch, which would fail for a branch origin does not publish.
func TestCreateFromALocalBaseNeedsNoFetch(t *testing.T) {
	r := newRepo(t)
	r.git("branch", "local-only")
	inDir(t, r.path, func() {
		if _, err := NewFlow().Create("new", "local-only"); err != nil {
			t.Fatal(err)
		}
		if out := r.git("worktree", "list", "--porcelain"); !strings.Contains(out, ".worktrees/new") {
			t.Errorf("worktree list:\n%s", out)
		}
	})
}

// TestCreateReportsAnUnfetchedBase checks a remote base that cannot be fetched
// names the local branch to use instead, and creates nothing.
func TestCreateReportsAnUnfetchedBase(t *testing.T) {
	r := newRepo(t).withOrigin()
	r.git("remote", "set-url", "origin", filepath.Join(r.root, "missing.git"))
	inDir(t, r.path, func() {
		_, err := NewFlow().Create("new", "origin/main")
		var unfetched *UnfetchedBase
		if !errors.As(err, &unfetched) {
			t.Fatalf("err = %v, want an UnfetchedBase", err)
		}
		if unfetched.Base != "origin/main" || unfetched.Local != "main" {
			t.Errorf("unfetched = %q, %q; want origin/main, main", unfetched.Base, unfetched.Local)
		}
		if unfetched.Err == nil {
			t.Error("the fetch error is lost")
		}
		if _, statErr := os.Stat(filepath.Join(r.path, ".worktrees", "new")); !os.IsNotExist(statErr) {
			t.Error("the worktree was created anyway")
		}
	})
}

// TestCreateCopiesTheIncludedFiles checks the new worktree gets the ignored
// files .worktreeinclude lists.
func TestCreateCopiesTheIncludedFiles(t *testing.T) {
	r := newRepo(t).withOrigin()
	r.write(".worktreeinclude", ".env\nREADME.md\n")
	r.write(".env", "SECRET=1\n")
	r.git("add", ".worktreeinclude")
	r.git("commit", "-m", "include file")
	r.git("push", "origin", "main")
	if err := os.WriteFile(filepath.Join(r.path, ".git", "info", "exclude"), []byte(".env\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	inDir(t, r.path, func() {
		if _, err := NewFlow().Create("new", "origin/main"); err != nil {
			t.Fatal(err)
		}
		if body, err := os.ReadFile(filepath.Join(r.path, ".worktrees", "new", ".env")); err != nil || string(body) != "SECRET=1\n" {
			t.Errorf(".env = %q, %v; want the copied file", body, err)
		}
	})
}

// TestCreateExcludesTheWorktreesDirectory checks the flow adds .worktrees/ to
// the git exclude when git does not ignore it yet.
func TestCreateExcludesTheWorktreesDirectory(t *testing.T) {
	r := newRepo(t).withOrigin()
	inDir(t, r.path, func() {
		if _, err := NewFlow().Create("new", "origin/main"); err != nil {
			t.Fatal(err)
		}
		body, err := os.ReadFile(filepath.Join(r.path, ".git", "info", "exclude"))
		if err != nil || !strings.Contains(string(body), ".worktrees/") {
			t.Errorf("exclude file: %v, %s", err, body)
		}
	})
}
