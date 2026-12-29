package worktree

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// repo is a temporary git repository with one commit on main and a bare
// origin that has it too.
type repo struct {
	t    *testing.T
	root string
	path string
}

func newRepo(t *testing.T) *repo {
	t.Helper()
	root := t.TempDir()
	path := filepath.Join(root, "project")
	mustMkdir(t, path)
	r := &repo{t: t, root: root, path: path}
	r.git("init", "-b", "main")
	r.git("config", "user.email", "test@example.com")
	r.git("config", "user.name", "Test")
	r.write("README.md", "hello\n")
	r.git("add", "README.md")
	r.git("commit", "-m", "first")
	return r
}

// withOrigin gives the repository a bare origin with main pushed.
func (r *repo) withOrigin() *repo {
	r.t.Helper()
	bare := filepath.Join(r.root, "origin.git")
	r.git("init", "--bare", bare)
	r.git("remote", "add", "origin", bare)
	r.git("push", "-u", "origin", "main")
	return r
}

func (r *repo) git(args ...string) string {
	r.t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = r.path
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

func (r *repo) write(name, content string) {
	r.t.Helper()
	path := filepath.Join(r.path, name)
	mustMkdir(r.t, filepath.Dir(path))
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		r.t.Fatal(err)
	}
}

func mustMkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o700); err != nil {
		t.Fatal(err)
	}
}

// inDir runs fn with the process in dir, which is where git runs.
func inDir(t *testing.T, dir string, fn func()) {
	t.Helper()
	previous, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(previous) }()
	fn()
}

func TestIsValidRefName(t *testing.T) {
	inDir(t, t.TempDir(), func() {
		for _, good := range []string{"feature/x", "fix-1", "v1.2"} {
			if !IsValidRefName(good) {
				t.Errorf("IsValidRefName(%q) = false, want true", good)
			}
		}
		for _, bad := range []string{"bad name", "x..y", "", "HEAD", "main~1"} {
			if IsValidRefName(bad) {
				t.Errorf("IsValidRefName(%q) = true, want false", bad)
			}
		}
	})
}

func TestIsWorktree(t *testing.T) {
	r := newRepo(t)
	wt := filepath.Join(r.root, "elsewhere")
	r.git("worktree", "add", "-b", "other", wt, "main")
	inDir(t, r.path, func() {
		abs, _ := filepath.EvalSymlinks(wt)
		if got, err := IsWorktree(abs); err != nil || !got {
			t.Errorf("IsWorktree(%q) = %v, %v; want true", abs, got, err)
		}
		if got, err := IsWorktree(filepath.Join(r.root, "none")); err != nil || got {
			t.Errorf("IsWorktree(none) = %v, %v; want false", got, err)
		}
	})
}

func TestLocalBranchAndRemote(t *testing.T) {
	r := newRepo(t).withOrigin()
	inDir(t, r.path, func() {
		if !BranchExists("main") {
			t.Error("BranchExists(main) = false")
		}
		if BranchExists("no-such-branch") {
			t.Error("BranchExists(no-such-branch) = true")
		}
		if !RemoteRefExists("origin/main") {
			t.Error("RemoteRefExists(origin/main) = false")
		}
		if RemoteRefExists("origin/nope") {
			t.Error("RemoteRefExists(origin/nope) = true")
		}
	})
}

func TestExcludeAddsOnce(t *testing.T) {
	r := newRepo(t)
	inDir(t, r.path, func() {
		if Ignored(".worktrees/") {
			t.Error("Ignored(.worktrees/) = true before exclude")
		}
		if err := Exclude(); err != nil {
			t.Fatal(err)
		}
		if !Ignored(".worktrees/") {
			t.Error("Ignored(.worktrees/) = false after exclude")
		}
		if err := Exclude(); err != nil {
			t.Fatal(err)
		}
		body, err := os.ReadFile(filepath.Join(r.path, ".git", "info", "exclude"))
		if err != nil {
			t.Fatal(err)
		}
		if n := strings.Count(string(body), ".worktrees/"); n != 1 {
			t.Errorf("exclude has .worktrees/ %d times, want 1:\n%s", n, body)
		}
	})
}

func TestDefaultBasePrefersOriginMain(t *testing.T) {
	r := newRepo(t).withOrigin()
	inDir(t, r.path, func() {
		if got := DefaultBase(); got != "origin/main" {
			t.Errorf("DefaultBase() = %q, want origin/main", got)
		}
	})
}

func TestDefaultBaseAlphabeticalOriginBranch(t *testing.T) {
	r := newRepo(t).withOrigin()
	r.git("branch", "alpha")
	r.git("push", "origin", "alpha")
	r.git("update-ref", "-d", "refs/remotes/origin/main")
	inDir(t, r.path, func() {
		if got := DefaultBase(); got != "origin/alpha" {
			t.Errorf("DefaultBase() = %q, want origin/alpha", got)
		}
	})
}

func TestDefaultBaseFallsBackToCurrentBranch(t *testing.T) {
	r := newRepo(t)
	inDir(t, r.path, func() {
		if got := DefaultBase(); got != "main" {
			t.Errorf("DefaultBase() = %q, want main", got)
		}
	})
}

func TestLocalBaseWhenFetchFails(t *testing.T) {
	r := newRepo(t).withOrigin()
	inDir(t, r.path, func() {
		if got := LocalBase("main"); got != "main" {
			t.Errorf("LocalBase(main) = %q, want main", got)
		}
		if got := LocalBase("nothing"); got != "main" {
			t.Errorf("LocalBase(nothing) = %q, want main", got)
		}
	})
}

func TestCreateWorktree(t *testing.T) {
	r := newRepo(t).withOrigin()
	inDir(t, r.path, func() {
		if err := CreateWorktree("feature/x", ".worktrees/feature-x", "origin/main"); err != nil {
			t.Fatal(err)
		}
		out := r.git("worktree", "list", "--porcelain")
		if !strings.Contains(out, ".worktrees/feature-x") {
			t.Errorf("worktree list:\n%s", out)
		}
		if !BranchExists("feature/x") {
			t.Error("feature/x was not created")
		}
		if err := CreateWorktree("feature/x", ".worktrees/feature-y", "origin/main"); err == nil {
			t.Error("CreateWorktree with an existing branch succeeded")
		}
	})
}

func TestCopyIncludedCopiesOnlyIgnoredFiles(t *testing.T) {
	r := newRepo(t)
	r.write(".worktreeinclude", ".env\nlocal/\nREADME.md\nmissing\n")
	r.write(".env", "SECRET=1\n")
	r.write("local/data.txt", "d\n")
	r.write("README.md", "tracked\n")
	r.git("add", "README.md", ".worktreeinclude")
	r.git("commit", "-m", "tracked files")
	ignored := filepath.Join(r.path, ".git", "info", "exclude")
	if err := os.WriteFile(ignored, []byte(".env\nlocal/\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	wt := filepath.Join(r.path, ".worktrees", "new")
	r.git("worktree", "add", "-b", "new", wt)
	inDir(t, wt, func() {
		if err := CopyIncluded(wt); err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{".env", "local/data.txt"} {
			if _, err := os.Stat(filepath.Join(wt, want)); err != nil {
				t.Errorf("%s was not copied: %v", want, err)
			}
		}
		if body, err := os.ReadFile(filepath.Join(wt, "README.md")); err != nil || string(body) != "tracked\n" {
			t.Errorf("README.md = %q, %v; want the tracked file", body, err)
		}
		if _, err := os.Stat(filepath.Join(wt, "missing")); !os.IsNotExist(err) {
			t.Errorf("missing was created: %v", err)
		}
	})
}

func TestCopyIncludedFailureKeepsTheWorktree(t *testing.T) {
	r := newRepo(t)
	r.write(".worktreeinclude", ".env\n")
	r.write(".env", "SECRET=1\n")
	r.git("add", ".worktreeinclude")
	r.git("commit", "-m", "include file")
	if err := os.WriteFile(filepath.Join(r.path, ".git", "info", "exclude"), []byte(".env\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	wt := filepath.Join(r.path, ".worktrees", "new")
	r.git("worktree", "add", "-b", "new", wt)
	// A directory where the file should go makes the copy fail.
	mustMkdir(t, filepath.Join(wt, ".env"))
	inDir(t, wt, func() {
		if err := CopyIncluded(wt); err == nil {
			t.Error("CopyIncluded(wt) = nil, want an error")
		}
	})
	if _, err := os.Stat(filepath.Join(wt, ".git")); err != nil {
		t.Errorf("the worktree was removed: %v", err)
	}
}

func TestWorktreeListShowsEveryWorktree(t *testing.T) {
	r := newRepo(t)
	wt := filepath.Join(r.root, "outside", "wt")
	r.git("worktree", "add", "-b", "outside", wt)
	inDir(t, r.path, func() {
		list, err := List()
		if err != nil {
			t.Fatal(err)
		}
		var paths []string
		for _, item := range list {
			paths = append(paths, item.Path)
		}
		if len(paths) != 2 {
			t.Fatalf("List() = %v, want the project and the outside worktree", paths)
		}
	})
}
