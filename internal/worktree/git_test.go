package worktree

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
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
	r.git("config", "core.autocrlf", "false") // Windows runners turn it on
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

func TestWorktreeAt(t *testing.T) {
	r := newRepo(t)
	wt := filepath.Join(r.root, "elsewhere")
	r.git("worktree", "add", "-b", "other", wt, "main")
	inDir(t, r.path, func() {
		abs, _ := filepath.EvalSymlinks(wt)
		list, err := List()
		if err != nil {
			t.Fatal(err)
		}
		if _, got, err := worktreeAt(list, abs); err != nil || !got {
			t.Errorf("WorktreeAt(%q) = %v, %v; want true", abs, got, err)
		}
		if _, got, err := worktreeAt(list, filepath.Join(r.root, "none")); err != nil || got {
			t.Errorf("WorktreeAt(none) = %v, %v; want false", got, err)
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

func TestDefaultBaseIsOriginsDefaultBranch(t *testing.T) {
	r := newRepo(t).withOrigin()
	r.git("push", "origin", "main:Alpha", "main:trunk")
	r.git("update-ref", "-d", "refs/remotes/origin/main")
	r.git("remote", "set-head", "origin", "trunk")
	inDir(t, r.path, func() {
		if got := DefaultBase(); got != "origin/trunk" {
			t.Errorf("DefaultBase() = %q, want origin/trunk", got)
		}
		if got := Bases(); slices.Contains(got, "origin") {
			t.Errorf("Bases() = %q lists origin/HEAD", got)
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

// TestReuseWorktreeChecksTheBranchOut checks the reuse path adds a worktree
// that checks out an existing branch, without a new branch.
func TestReuseWorktreeChecksTheBranchOut(t *testing.T) {
	r := newRepo(t)
	r.git("branch", "feature")
	inDir(t, r.path, func() {
		if err := ReuseWorktree("feature", ".worktrees/feature"); err != nil {
			t.Fatal(err)
		}
		out := r.git("worktree", "list", "--porcelain")
		if !strings.Contains(out, ".worktrees/feature") {
			t.Errorf("worktree list:\n%s", out)
		}
		if branch := r.git("-C", ".worktrees/feature", "rev-parse", "--abbrev-ref", "HEAD"); branch != "feature" {
			t.Errorf("branch = %q, want feature", branch)
		}
		if err := ReuseWorktree("feature", ".worktrees/feature-2"); err == nil {
			t.Error("ReuseWorktree of a checked-out branch succeeded")
		}
	})
}

// TestCreateWithoutABaseReusesAKnownBranch checks the create flow with no
// base walks the reuse step for a branch that exists.
func TestCreateWithoutABaseReusesAKnownBranch(t *testing.T) {
	r := newRepo(t).withOrigin()
	r.git("branch", "feature")
	inDir(t, r.path, func() {
		if _, err := NewFlow().Create("feature", ""); err != nil {
			t.Fatal(err)
		}
		if branch := r.git("-C", ".worktrees/feature", "rev-parse", "--abbrev-ref", "HEAD"); branch != "feature" {
			t.Errorf("branch = %q, want feature", branch)
		}
	})
}

// TestCreateWithoutABaseUsesTheDefault checks the create flow with no base
// forks a new branch from the default base.
func TestCreateWithoutABaseUsesTheDefault(t *testing.T) {
	r := newRepo(t).withOrigin()
	inDir(t, r.path, func() {
		if _, err := NewFlow().Create("new", ""); err != nil {
			t.Fatal(err)
		}
		if !BranchExists("new") {
			t.Error("the branch new was not created")
		}
		if branch := r.git("-C", ".worktrees/new", "rev-parse", "--abbrev-ref", "HEAD"); branch != "new" {
			t.Errorf("branch = %q, want new", branch)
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

// TestCopyIncludedCopiesTheIgnoredFilesOfADirectory lists directories git does
// not ignore, but that hold ignored files.
func TestCopyIncludedCopiesTheIgnoredFilesOfADirectory(t *testing.T) {
	for entry, want := range map[string][]string{
		"config":     {"config/deep/b.local", "config/secret.local"},
		"config/":    {"config/deep/b.local", "config/secret.local"},
		".":          {"cache/clone/file", "config/deep/b.local", "config/secret.local"},
		"cache":      {"cache/clone/file"}, // a repository of its own
		"*.local":    nil,                  // no wildcards
		"../project": nil,
	} {
		t.Run(entry, func(t *testing.T) {
			r := newRepo(t)
			r.write(".gitignore", "*.local\ncache/\n.worktrees/\n")
			r.write(".worktreeinclude", entry+"\n")
			r.write("config/app.toml", "tracked\n")
			r.git("add", ".")
			r.git("commit", "-m", "tracked files")
			r.write("config/secret.local", "s\n")
			r.write("config/deep/b.local", "b\n")
			r.write("config/untracked", "u\n")
			r.write("cache/clone/file", "f\n")
			r.git("init", "cache/clone")
			r.git("worktree", "add", "-b", "other", ".worktrees/other")
			wt := filepath.Join(r.path, ".worktrees", "new")
			r.git("worktree", "add", "-b", "new", wt)
			inDir(t, wt, func() {
				if err := CopyIncluded(wt); err != nil {
					t.Fatal(err)
				}
			})
			if _, err := os.Stat(filepath.Join(wt, ".worktrees")); !os.IsNotExist(err) {
				t.Errorf("the worktrees were copied: %v", err)
			}
			tracked := []string{".gitignore", ".worktreeinclude", "README.md", "config/app.toml"}
			var got []string
			err := filepath.WalkDir(wt, func(path string, item os.DirEntry, err error) error {
				if err != nil {
					return err
				}
				if item.Name() == ".git" && item.IsDir() {
					return filepath.SkipDir
				}
				rel, err := filepath.Rel(wt, path)
				rel = filepath.ToSlash(rel)
				if !item.IsDir() && rel != ".git" && !slices.Contains(tracked, rel) {
					got = append(got, rel)
				}
				return err
			})
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got, want) {
				t.Errorf("copied %q, want %q", got, want)
			}
		})
	}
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

// TestLocateCreateWithoutABaseChecksOutAKnownBranch goes through the real
// Locate, which the launcher and the command line use.
func TestLocateCreateWithoutABaseChecksOutAKnownBranch(t *testing.T) {
	r := newRepo(t).withOrigin()
	r.git("branch", "feature")
	r.git("push", "origin", "main:remote-only")
	r.git("fetch", "origin")
	inDir(t, r.path, func() {
		for _, name := range []string{"feature", "remote-only"} {
			if _, _, err := DefaultLocate().ResolveWorktree(name, ""); err != nil {
				t.Fatal(err)
			}
			if branch := r.git("-C", ".worktrees/"+name, "rev-parse", "--abbrev-ref", "HEAD"); branch != name {
				t.Errorf("branch = %q, want %q", branch, name)
			}
		}
		if upstream := r.git("rev-parse", "--abbrev-ref", "remote-only@{upstream}"); upstream != "origin/remote-only" {
			t.Errorf("upstream = %q, want origin/remote-only", upstream)
		}
	})
}

// TestCreateReportsWhyGitRefuses checks a checkout git refuses keeps git's
// reason, and a bad name is told apart.
func TestCreateReportsWhyGitRefuses(t *testing.T) {
	r := newRepo(t)
	inDir(t, r.path, func() {
		if _, err := NewFlow().Create("main", ""); err == nil || !strings.Contains(err.Error(), "git worktree add") {
			t.Errorf("err = %v, want git's reason", err)
		}
		if _, err := NewFlow().Create("bad name", ""); !errors.Is(err, ErrInvalidName) {
			t.Errorf("err = %v, want ErrInvalidName", err)
		}
	})
}

// TestDotDotIsNotAnExistingWorktree checks ".." does not resolve to the main
// checkout.
func TestDotDotIsNotAnExistingWorktree(t *testing.T) {
	r := newRepo(t)
	inDir(t, r.path, func() {
		if _, exists, err := DefaultLocate().ResolveWorktree("..", ""); exists || !errors.Is(err, ErrInvalidName) {
			t.Errorf("exists = %v, err = %v; want ErrInvalidName", exists, err)
		}
	})
}

// TestAFolderOfAnotherBranchIsAnError checks feature-x does not move into the
// worktree of feature/x.
func TestAFolderOfAnotherBranchIsAnError(t *testing.T) {
	r := newRepo(t)
	r.git("branch", "feature/x")
	inDir(t, r.path, func() {
		if _, err := NewFlow().Create("feature/x", ""); err != nil {
			t.Fatal(err)
		}
		_, _, err := DefaultLocate().ResolveWorktree("feature-x", "")
		if err == nil || !strings.Contains(err.Error(), `branch "feature/x"`) {
			t.Errorf("err = %v, want the other branch named", err)
		}
	})
}

// TestKnownBranchNamesWithRemotes checks an origin branch checks out when a
// second remote has it too, and its origin/ spelling is refused.
func TestKnownBranchNamesWithRemotes(t *testing.T) {
	r := newRepo(t).withOrigin()
	r.git("push", "origin", "main:feat")
	r.git("fetch", "origin")
	r.git("remote", "add", "upstream", r.git("remote", "get-url", "origin"))
	r.git("fetch", "upstream")
	inDir(t, r.path, func() {
		if _, err := Known("origin/feat"); !errors.Is(err, ErrInvalidName) {
			t.Errorf("err = %v, want origin/feat refused", err)
		}
		if _, err := NewFlow().Create("feat", ""); err != nil {
			t.Fatal(err)
		}
		if upstream := r.git("rev-parse", "--abbrev-ref", "feat@{upstream}"); upstream != "origin/feat" {
			t.Errorf("upstream = %q, want origin/feat", upstream)
		}
	})
}

func TestCheckoutRootWhenGitFails(t *testing.T) {
	r := newRepo(t)
	below := filepath.Join(r.path, "below")
	mustMkdir(t, below)
	t.Setenv("PATH", "")

	inDir(t, below, func() {
		if got := CheckoutRoot(); filepath.Base(got) != "project" {
			t.Errorf("CheckoutRoot() = %q, want %s", got, r.path)
		}
	})
	inDir(t, r.root, func() {
		if got := CheckoutRoot(); got != "" {
			t.Errorf("outside a repository: %q", got)
		}
	})
}
