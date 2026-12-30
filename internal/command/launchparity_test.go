package command

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/maximhq/bifrost/cli/internal/mcp"
	"github.com/maximhq/bifrost/cli/internal/testenv"
	"github.com/maximhq/bifrost/cli/internal/worktree"
)

// launchFixture runs an agent stub that records each command line, with a
// worktree that is a plain directory.
type launchFixture struct {
	runner   *Runner
	stderr   *bytes.Buffer
	log, dir string
}

func newLaunchFixture(t *testing.T) *launchFixture {
	t.Helper()
	if mcp.Managed() {
		t.Skip("this machine has a managed-mcp.json")
	}
	testenv.SetHome(t, t.TempDir())
	runner, _, store := newTestRunner(t, testRoundTripFunc(func(request *http.Request) (*http.Response, error) {
		return jsonResponse(request, `{"data":[{"id":"p/m"}]}`), nil
	}))
	store["test:virtual-key"] = "sk-bf-test"
	stderr := &bytes.Buffer{}
	runner.ErrOut = stderr
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	runner.worktrees = worktree.Locate{
		Existing: func(string) (string, bool, error) { return dir, true, nil },
		Create:   func(string, string) (string, error) { return dir, nil },
	}
	bin := t.TempDir()
	log := filepath.Join(bin, "log")
	name, script := "claude", "#!/bin/sh\necho \"$@\" >> '"+log+"'\n"
	if runtime.GOOS == "windows" {
		name, script = name+".bat", "@echo %* >> \""+log+"\"\r\n"
	}
	if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return &launchFixture{runner: runner, stderr: stderr, log: log, dir: dir}
}

// launch runs bifrost with args and returns the command lines the stub got.
func (f *launchFixture) launch(t *testing.T, args ...string) []string {
	t.Helper()
	if err := f.runner.Run(context.Background(), args); err != nil {
		t.Fatalf("%v: %v", args, err)
	}
	body, err := os.ReadFile(f.log)
	if err != nil {
		t.Fatalf("%v did not run the agent: %v", args, err)
	}
	lines := strings.Split(strings.TrimSpace(string(body)), "\n")
	for i := range lines {
		lines[i] = strings.TrimSpace(lines[i]) // cmd's echo leaves a space
	}
	return lines
}

// Every way to start an agent gives it the same arguments and MCP server.
func TestEveryFormLaunchesClaudeTheSame(t *testing.T) {
	// Each of these is also a Bifrost flag somewhere else.
	const own = "--debug --output json --context x --base-url y --quiet --timeout 1s --verbose"
	for _, form := range [][]string{
		{"claude"},
		{"run", "claude"},
		{"claude", "--worktree", "w"},
		{"--worktree", "w", "claude"},
		{"--worktree=w", "claude", "--worktree-base="},
		{"--worktree", "w", "run", "claude"},
		{"run", "--worktree", "w", "claude"},
		{"--debug", "--worktree", "w", "claude"},
		{"--worktree", "w", "--debug", "claude"},
		{"--worktree", "claude", "claude"},
	} {
		t.Run(strings.Join(form, " "), func(t *testing.T) {
			f := newLaunchFixture(t)
			calls := f.launch(t, append(form, strings.Fields(own)...)...)
			last := calls[len(calls)-1]
			if !strings.Contains(last, "--mcp-config=") || !strings.HasSuffix(last, own) {
				t.Errorf("claude got %q, want the MCP server and %q", last, own)
			}
			if !strings.Contains(f.stderr.String(), "MCP: this session has the gateway's MCP server") {
				t.Errorf("stderr = %q", f.stderr)
			}
		})
	}
}

func TestLaunchRemovesASavedKeyOfItsDirectory(t *testing.T) {
	f := newLaunchFixture(t)
	key, err := json.Marshal(filepath.ToSlash(f.dir))
	if err != nil {
		t.Fatal(err)
	}
	saved := `{"projects":{` + string(key) + `:{"mcpServers":{"bifrost":{"type":"http","url":"https://old.example/mcp",` +
		`"headers":{"Authorization":"Bearer sk-bf-old"}}}}}}`
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".claude.json"), []byte(saved), 0o600); err != nil {
		t.Fatal(err)
	}
	calls := f.launch(t, "claude", "--worktree", "w")
	if calls[0] != "mcp remove -s local bifrost" {
		t.Errorf("claude ran %q, want the removal first", calls)
	}
}

func TestLauncherFlagsThatCannotApplyToAnAgent(t *testing.T) {
	for _, flag := range [][]string{{"--no-resume"}, {"--config", "x.json"}} {
		t.Run(flag[0], func(t *testing.T) {
			f := newLaunchFixture(t)
			err := f.runner.Run(context.Background(), append(flag, "claude"))
			want := flag[0] + " applies to the launcher only; remove it or the agent name"
			if err == nil || err.Error() != want {
				t.Errorf("err = %v, want %q", err, want)
			}
			if _, statErr := os.Stat(f.log); statErr == nil {
				t.Error("the agent ran")
			}
		})
	}
}
