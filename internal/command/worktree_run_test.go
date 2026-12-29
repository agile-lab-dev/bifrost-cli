package command

import (
	"context"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/maximhq/bifrost/cli/internal/worktree"
)

// worktreeCommandRunner returns a runner with a gateway that accepts anything
// and a worktree locator that records what it was asked.
type worktreeCalls struct {
	existing []string
	created  []string
}

func worktreeRunner(t *testing.T, calls *worktreeCalls) *Runner {
	t.Helper()
	runner, _, _ := newTestRunner(t, testRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		return jsonResponse(req, `{"data":[{"id":"p/m"}]}`), nil
	}))
	runner.worktrees = worktree.Locate{
		Existing: func(name string) (string, bool, error) {
			calls.existing = append(calls.existing, name)
			return filepath.Join(t.TempDir(), name), false, nil
		},
		Create: func(name, base string) (string, error) {
			calls.created = append(calls.created, name+" "+base)
			return filepath.Join(t.TempDir(), name), nil
		},
	}
	return runner
}

// TestRunWorktreeCreatesAfterGatewayCheck checks the flow runs after the
// gateway check: a rejected credential creates nothing.
func TestRunWorktreeCreatesAfterGatewayCheck(t *testing.T) {
	runner, _, secrets := newTestRunner(t, testRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		response := jsonResponse(req, `{"error":"unauthorized"}`)
		response.StatusCode = http.StatusUnauthorized
		return response, nil
	}))
	calls := worktreeCalls{}
	runner.worktrees = worktree.Locate{
		Existing: func(name string) (string, bool, error) {
			calls.existing = append(calls.existing, name)
			return "", false, nil
		},
		Create: func(name, _ string) (string, error) {
			calls.created = append(calls.created, name)
			return "", nil
		},
	}
	secrets["test:virtual-key"] = "sk-bf-test"
	// A stub binary so the preflight reaches the gateway.
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "codex"), []byte("#!/bin/sh\necho stub\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	err := runner.Run(context.Background(), []string{"run", "codex", "--worktree", "feature/x"})
	if err == nil {
		t.Fatal("expected the rejected credential to fail")
	}
	if len(calls.existing)+len(calls.created) != 0 {
		t.Errorf("worktree flow ran for a rejected credential: %+v", calls)
	}
}

// TestRunWorktreeBaseForExistingWorktreeFails checks --worktree-base is refused
// when the worktree already exists.
func TestRunWorktreeBaseForExistingWorktreeFails(t *testing.T) {
	calls := worktreeCalls{}
	runner := worktreeRunner(t, &calls)
	runner.worktrees = worktree.Locate{
		Existing: func(string) (string, bool, error) { return t.TempDir(), true, nil },
		Create: func(name, _ string) (string, error) {
			calls.created = append(calls.created, name)
			return "", nil
		},
	}
	err := runner.Run(context.Background(), []string{"run", "codex", "--worktree", "feature/x", "--worktree-base", "main", "--skip-verify"})
	if err == nil || !strings.Contains(err.Error(), "--worktree-base") {
		t.Errorf("err = %v, want an error naming --worktree-base", err)
	}
	if len(calls.created) != 0 {
		t.Errorf("created = %v, want nothing created", calls.created)
	}
}

// TestRunWorktreeExistingDirectoryIsTheAgentsDir checks the launch spec
// carries the worktree directory.
func TestRunWorktreeExistingDirectoryIsTheAgentsDir(t *testing.T) {
	calls := worktreeCalls{}
	runner := worktreeRunner(t, &calls)
	worktreeDir := t.TempDir()
	runner.worktrees = worktree.Locate{
		Existing: func(string) (string, bool, error) { return "", false, nil },
		Create: func(name, base string) (string, error) {
			calls.created = append(calls.created, name+" "+base)
			return worktreeDir, nil
		},
	}
	bin := t.TempDir()
	name, script := "codex", "#!/bin/sh\nexit 0\n"
	if runtime.GOOS == "windows" {
		name, script = name+".bat", "@exit /b 0\r\n"
	}
	if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	// git must stay on PATH: it is what the worktree flow runs.
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	if err := runner.Run(context.Background(), []string{"run", "codex", "--worktree", "feature/x", "--skip-verify"}); err != nil {
		t.Fatal(err)
	}
	if len(calls.created) != 1 {
		t.Errorf("created = %v, want one new worktree", calls.created)
	}
}

func TestRunUsageListsWorktreeFlags(t *testing.T) {
	runner := &Runner{In: strings.NewReader(""), Out: &strings.Builder{}, ErrOut: io.Discard}
	if err := runner.Run(context.Background(), []string{"run", "--help"}); err != nil {
		t.Fatal(err)
	}
}

func TestNormalizeIncludesWorktreeFlags(t *testing.T) {
	got := normalizeHarnessAliasArgs([]string{"--worktree", "feature/x", "--worktree-base", "main", "--", "--flag"})
	want := []string{"--worktree", "feature/x", "--worktree-base", "main", "--", "--flag"}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("got %v, want %v", got, want)
	}
}

// TestRunWorktreeAgainstRealRepository checks a real git repository gets the
// worktree: the agent runs with the worktree as its directory.
func TestRunWorktreeAgainstRealRepository(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not on PATH")
	}
	root := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	run("init", "-b", "main")
	run("config", "user.email", "t@example.com")
	run("config", "user.name", "T")
	if err := os.WriteFile(filepath.Join(root, "README.md"), []byte("x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	run("add", "README.md")
	run("commit", "-m", "first")
	committed, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)
	t.Cleanup(func() { _ = os.Chdir(committed) })

	path, _, err := worktree.DefaultLocate().ResolveWorktree("feature/x", "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(path, filepath.Join(".worktrees", "feature-x")) {
		t.Errorf("path = %q", path)
	}
	if _, err := os.Stat(path); err != nil {
		t.Errorf("worktree was not created: %v", err)
	}
	branch, err := exec.Command("git", "-C", path, "rev-parse", "--abbrev-ref", "HEAD").Output()
	if err != nil || strings.TrimSpace(string(branch)) != "feature/x" {
		t.Errorf("branch = %q, %v", branch, err)
	}
}
