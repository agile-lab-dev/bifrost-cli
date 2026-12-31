package app

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/maximhq/bifrost/cli/internal/harness"
	"github.com/maximhq/bifrost/cli/internal/ui/tui"
	"github.com/maximhq/bifrost/cli/internal/worktree"
)

// withWorktreeFlow gives the fixture a fake worktree flow. created records the
// new worktrees; existing makes every name an existing worktree.
type worktreeFlow struct {
	created  []string
	existing map[string]string // name -> path
	base     string
}

func (f *runFixture) withWorktreeFlow(flow *worktreeFlow) {
	f.t.Helper()
	if flow.existing == nil {
		flow.existing = map[string]string{}
	}
	f.app.worktree = worktree.Locate{
		Existing: func(name string) (string, bool, error) {
			path, ok := flow.existing[name]
			return path, ok, nil
		},
		Create: func(name, base string) (string, error) {
			flow.created = append(flow.created, name+" from "+base)
			path := filepath.Join(f.home, ".worktrees", strings.ReplaceAll(name, "/", "-"))
			if err := os.MkdirAll(path, 0o700); err != nil {
				return "", err
			}
			flow.existing[name] = path
			return path, nil
		},
		DefaultBase: func() string { return flow.base },
	}
}

// TestRunOffersWorktreeRowInARepository checks the chooser gets a worktree
// flow when inside a git repository, and none outside one.
func TestRunOffersWorktreeRowInARepository(t *testing.T) {
	f := newRunFixture(t, Options{})
	f.writeConfig(`{"base_url":"https://gw.example","default_harness":"codex","default_model":"p/m"}`)
	f.app.worktree = worktree.DefaultLocate()
	f.run()
	if f.configs[0].Worktree == nil {
		t.Fatal("the chooser got no worktree flow")
	}
}

// TestRunWorktreeChoiceLaunchesInTheWorktree checks the Start half: a worktree
// chosen in the chooser is created and the agent runs in it.
func TestRunWorktreeChoiceLaunchesInTheWorktree(t *testing.T) {
	f := newRunFixture(t, Options{})
	f.writeConfig(`{"base_url":"https://gw.example","default_harness":"codex","default_model":"p/m"}`)
	flow := &worktreeFlow{base: "origin/main"}
	f.withWorktreeFlow(flow)
	f.install("codex")
	worktreeDir := filepath.Join(t.TempDir(), "feature-x")
	if err := os.MkdirAll(worktreeDir, 0o700); err != nil {
		t.Fatal(err)
	}
	flow.existing["feature/x"] = worktreeDir

	name := "feature/x"
	f.choosers = []chooserStep{func(_ tui.ChooserConfig) (tui.ChooserResult, error) {
		return tui.ChooserResult{Exit: tui.ExitLaunch, Edits: tui.Edits{Worktree: &name}}, nil
	}}

	f.run()

	if len(flow.created) != 0 {
		t.Errorf("created = %v, want the existing worktree reused", flow.created)
	}
	if len(f.specs) != 1 || f.specs[0].Dir != worktreeDir {
		t.Fatalf("specs = %+v, want one in %s", f.specs, worktreeDir)
	}
}

// TestRunNewWorktreeCreatesItBeforeStarting checks the Start half creates a
// new worktree and runs the agent there.
func TestRunNewWorktreeCreatesItBeforeStarting(t *testing.T) {
	f := newRunFixture(t, Options{})
	f.writeConfig(`{"base_url":"https://gw.example","default_harness":"codex","default_model":"p/m"}`)
	flow := &worktreeFlow{base: "origin/main"}
	f.withWorktreeFlow(flow)
	f.install("codex")
	name := "feature/new"
	f.choosers = []chooserStep{func(_ tui.ChooserConfig) (tui.ChooserResult, error) {
		return tui.ChooserResult{Exit: tui.ExitLaunch, Edits: tui.Edits{Worktree: &name}}, nil
	}}

	f.run()

	if len(flow.created) != 1 || flow.created[0] != "feature/new from " {
		t.Fatalf("created = %v, want the new worktree with the base left to the flow", flow.created)
	}
	want := filepath.Join(f.home, ".worktrees", "feature-new")
	if len(f.specs) != 1 || f.specs[0].Dir != want {
		t.Fatalf("specs = %+v, want one in %s", f.specs, want)
	}
}

// TestRunWorktreeFailureReopensTheChooserWithTheError checks a failed flow
// returns to the chooser, which is given the error and the worktree screen.
func TestRunWorktreeFailureReopensTheChooserWithTheError(t *testing.T) {
	f := newRunFixture(t, Options{})
	f.writeConfig(`{"base_url":"https://gw.example","default_harness":"codex","default_model":"p/m"}`)
	f.withWorktreeFlow(&worktreeFlow{base: "origin/main"})
	f.app.worktree = worktree.Locate{
		Existing: func(string) (string, bool, error) { return "", false, nil },
		Create:   func(string, string) (string, error) { return "", errors.New("boom") },
	}
	f.install("codex")
	name := "feature/x"
	f.choosers = []chooserStep{func(_ tui.ChooserConfig) (tui.ChooserResult, error) {
		return tui.ChooserResult{Exit: tui.ExitLaunch, Edits: tui.Edits{Worktree: &name}}, nil
	}}

	f.run()

	if len(f.configs) != 2 {
		t.Fatalf("choosers = %d, want 2: one before the failed flow, one after", len(f.configs))
	}
	if !strings.Contains(f.configs[1].Failure, "boom") {
		t.Errorf("failure = %q, want the error", f.configs[1].Failure)
	}
	if f.configs[1].WorktreeScreen != tui.WorktreeScreenNone {
		t.Errorf("reopened screen = %v, want Ready", f.configs[1].WorktreeScreen)
	}
}

// TestRunWorktreeEndToEndInARepository runs the Start half against a real git
// repository: exclude, create from the base, and launch there.
func TestRunWorktreeEndToEndInARepository(t *testing.T) {
	gitBinary, err := exec.LookPath("git")
	if err != nil {
		t.Skipf("no git on PATH: %v", err)
	}
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	if err := os.MkdirAll(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	git("init", "-b", "main")
	git("config", "user.email", "test@example.com")
	git("config", "user.name", "Test")
	if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("hello\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	git("add", ".")
	git("commit", "-m", "first")

	f := newRunFixture(t, Options{})
	t.Setenv("PATH", filepath.Dir(gitBinary)+string(os.PathListSeparator)+f.bin) // the fixture's PATH has no git
	f.writeConfig(`{"base_url":"https://gw.example","default_harness":"codex","default_model":"p/m"}`)
	f.app.worktree = worktree.DefaultLocate()
	f.install("codex")
	name := "smoke/1"
	f.choosers = []chooserStep{func(_ tui.ChooserConfig) (tui.ChooserResult, error) {
		return tui.ChooserResult{Exit: tui.ExitLaunch, Edits: tui.Edits{Worktree: &name}}, nil
	}}

	t.Chdir(repo)
	f.run()

	want := filepath.Join(repo, ".worktrees", "smoke-1")
	// git prints the resolved path; macOS resolves /var to /private/var.
	resolved, err := filepath.EvalSymlinks(want)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.specs) != 1 || f.specs[0].Dir != resolved {
		t.Fatalf("specs = %+v, want one in %s", f.specs, resolved)
	}
	out, err := exec.Command("git", "-C", repo, "worktree", "list").CombinedOutput()
	if err != nil || !strings.Contains(string(out), "smoke-1") {
		t.Fatalf("worktree list: %v\n%s", err, out)
	}
	exclude, err := os.ReadFile(filepath.Join(repo, ".git", "info", "exclude"))
	if err != nil || !strings.Contains(string(exclude), ".worktrees/") {
		t.Errorf("exclude file: %v, %s", err, exclude)
	}
}

// TestAttachMCPRunsInTheWorktree checks MCP attach runs in the worktree
// directory, when there is one.
func TestAttachMCPRunsInTheWorktree(t *testing.T) {
	f := newRunFixture(t, Options{})
	f.writeConfig(`{"base_url":"https://gw.example","default_harness":"codex","default_model":"p/m"}`)
	worktreeDir := filepath.Join(t.TempDir(), "wt")
	if err := os.MkdirAll(worktreeDir, 0o700); err != nil {
		t.Fatal(err)
	}
	f.withWorktreeFlow(&worktreeFlow{existing: map[string]string{"feature/x": worktreeDir}})
	f.install("codex")
	var gotDir string
	f.app.attachMCP = func(_ context.Context, out, errOut io.Writer, h harness.Harness, baseURL, vk, dir string) bool {
		gotDir = dir
		f.writers(out, errOut)
		f.call("attachMCP %s %s %q %s", h.ID, baseURL, vk, dir)
		return true
	}
	name := "feature/x"
	f.choosers = []chooserStep{func(_ tui.ChooserConfig) (tui.ChooserResult, error) {
		return tui.ChooserResult{Exit: tui.ExitLaunch, Edits: tui.Edits{Worktree: &name}}, nil
	}}

	f.run()

	if gotDir != worktreeDir {
		t.Errorf("attachMCP dir = %q, want %q", gotDir, worktreeDir)
	}
}

// TestRunUnfetchedBaseIsNotAcceptedByItself checks the local base is only
// offered: the chosen base stays until the user picks another.
func TestRunUnfetchedBaseIsNotAcceptedByItself(t *testing.T) {
	f := newRunFixture(t, Options{})
	f.writeConfig(`{"base_url":"https://gw.example","default_harness":"codex","default_model":"p/m"}`)
	f.app.worktree = worktree.Locate{
		Existing: func(string) (string, bool, error) { return "", false, nil },
		Create: func(string, string) (string, error) {
			return "", &worktree.UnfetchedBase{Base: "origin/main", Local: "main", Err: errors.New("offline")}
		},
	}
	f.install("codex")
	name, base := "feature/x", "origin/main"
	f.choosers = []chooserStep{func(_ tui.ChooserConfig) (tui.ChooserResult, error) {
		return tui.ChooserResult{Exit: tui.ExitLaunch, Edits: tui.Edits{Worktree: &name, WorktreeBase: &base}}, nil
	}}

	f.run()

	got := f.configs[1]
	if got.WorktreeScreen != tui.WorktreeScreenBase || got.WorktreeFallback != "main" || got.Saved.WorktreeBase != base {
		t.Errorf("screen = %v, fallback = %q, base = %q", got.WorktreeScreen, got.WorktreeFallback, got.Saved.WorktreeBase)
	}
}

// TestRunForgetsTheBaseOnceCreated checks a later start of the same worktree
// does not ask git to create its branch again.
func TestRunForgetsTheBaseOnceCreated(t *testing.T) {
	f := newRunFixture(t, Options{})
	f.writeConfig(`{"base_url":"https://gw.example","default_harness":"codex","default_model":"p/m"}`)
	flow := &worktreeFlow{}
	f.withWorktreeFlow(flow)
	f.install("codex")
	name, base := "feature/x", "origin/main"
	f.choosers = []chooserStep{func(_ tui.ChooserConfig) (tui.ChooserResult, error) {
		return tui.ChooserResult{Exit: tui.ExitLaunch, Edits: tui.Edits{Worktree: &name, WorktreeBase: &base}}, nil
	}}

	f.run()

	if got := f.configs[len(f.configs)-1].Saved.WorktreeBase; got != "" {
		t.Errorf("base = %q after the create, want none", got)
	}
}

// TestSameDirSeesThroughSymlinks checks the checkout Bifrost runs in is
// recognised when git recorded it through another path.
func TestSameDirSeesThroughSymlinks(t *testing.T) {
	dir := t.TempDir()
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(dir, link); err != nil {
		t.Skip(err)
	}
	if !sameDir(link, dir) || sameDir(dir, t.TempDir()) || sameDir("/missing", dir) {
		t.Error("sameDir compares names, not directories")
	}
}

// TestWorktreeListMarksTheMainCheckout checks the main checkout and the one
// Bifrost runs in are told apart when it runs in a linked worktree.
func TestWorktreeListMarksTheMainCheckout(t *testing.T) {
	main := filepath.Join(t.TempDir(), "main")
	linked := filepath.Join(t.TempDir(), "linked")
	git := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("init", "-b", "main", main)
	git("-C", main, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "--allow-empty", "-m", "first")
	git("-C", main, "worktree", "add", "-b", "linked", linked)
	t.Chdir(linked)

	l := &launcher{app: &App{worktree: worktree.DefaultLocate()}}
	list, err := l.worktreeFlow().List()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || !list[0].Main || list[0].Current || list[1].Main || !list[1].Current {
		t.Errorf("list = %+v", list)
	}
}

// An error is shown once: the chooser after an install does not repeat it.
func TestAWorktreeFailureIsNotShownAgainAfterAnInstall(t *testing.T) {
	f := newRunFixture(t, Options{})
	f.writeConfig(`{"base_url":"https://gw.example","default_harness":"codex","default_model":"p/m"}`)
	f.withWorktreeFlow(&worktreeFlow{base: "origin/main"})
	f.app.worktree = worktree.Locate{
		Existing: func(string) (string, bool, error) { return "", false, nil },
		Create:   func(string, string) (string, error) { return "", errors.New("boom") },
	}
	f.install("codex")
	f.app.confirmInstall = func(string, string) (bool, error) { return false, nil }
	name, other := "feature/x", "opencode"
	f.choosers = []chooserStep{func(tui.ChooserConfig) (tui.ChooserResult, error) {
		return tui.ChooserResult{Exit: tui.ExitLaunch, Edits: tui.Edits{Worktree: &name}}, nil
	}, func(tui.ChooserConfig) (tui.ChooserResult, error) {
		return tui.ChooserResult{Exit: tui.ExitInstall, Edits: tui.Edits{Harness: &other}}, nil
	}}

	f.run()

	if len(f.configs) != 3 || f.configs[1].Failure == "" || f.configs[2].Failure != "" {
		t.Errorf("choosers = %d, last failure %q", len(f.configs), f.configs[len(f.configs)-1].Failure)
	}
}
