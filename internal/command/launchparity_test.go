package command

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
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
	for _, name := range []string{"claude", "codex"} {
		script := "#!/bin/sh\necho \"$@\" >> '" + log + "'\npwd -P > '" + log + ".cwd'\n"
		if runtime.GOOS == "windows" {
			name, script = name+".bat", "@echo %* >> \""+log+"\"\r\n@cd > \""+log+".cwd\"\r\n"
		}
		if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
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

// wantDir checks where the agent ran.
func (f *launchFixture) wantDir(t *testing.T, want string) {
	t.Helper()
	body, err := os.ReadFile(f.log + ".cwd")
	if err != nil {
		t.Fatal(err)
	}
	got, gotErr := os.Stat(strings.TrimSpace(string(body)))
	expected, wantErr := os.Stat(want)
	if gotErr != nil || wantErr != nil || !os.SameFile(got, expected) {
		t.Errorf("the agent ran in %q, want %q", body, want)
	}
}

// Every way to start an agent gives it the same arguments and MCP server.
func TestEveryFormLaunchesTheSame(t *testing.T) {
	// Each of these is also a Bifrost flag somewhere else.
	const own = "--debug --output json --context x --base-url y --quiet --timeout 1s --verbose"
	for _, agent := range []struct{ name, server, message string }{
		{"claude", "--mcp-config=", "MCP: this session has the gateway's MCP server"},
		{"codex", "", "MCP: Codex CLI "},
	} {
		for _, form := range [][]string{
			{agent.name},
			{"run", agent.name},
			{agent.name, "--worktree", "w"},
			{"--worktree", "w", agent.name},
			{"--worktree=w", agent.name, "--worktree-base="},
			{"--worktree", "w", "run", agent.name},
			{"run", "--worktree", "w", agent.name},
			{"--debug", "--worktree", "w", agent.name},
			{"--worktree", "w", "--debug", agent.name},
			{"--worktree", agent.name, agent.name},
		} {
			t.Run(strings.Join(form, " "), func(t *testing.T) {
				f := newLaunchFixture(t)
				calls := f.launch(t, append(form, strings.Fields(own)...)...)
				last := calls[len(calls)-1]
				if !strings.Contains(last, agent.server) || !strings.HasSuffix(last, own) {
					t.Errorf("%s got %q, want %q and %q", agent.name, last, agent.server, own)
				}
				if !strings.Contains(f.stderr.String(), agent.message) {
					t.Errorf("stderr = %q", f.stderr)
				}
				want := f.dir
				if !strings.Contains(strings.Join(form, " "), "--worktree") {
					var err error
					if want, err = os.Getwd(); err != nil {
						t.Fatal(err)
					}
				}
				f.wantDir(t, want)
			})
		}
	}
}

// A project flag must not hide the worktree flags from the early check.
func TestProjectFlagsDoNotHideTheWorktreeFlags(t *testing.T) {
	for _, form := range [][]string{{"codex"}, {"run", "codex"}} {
		t.Run(strings.Join(form, " "), func(t *testing.T) {
			f := newLaunchFixture(t)
			f.launch(t, append(form, "--project-id", "p1", "--skip-verify")...)
			if strings.Contains(f.stderr.String(), "flag provided but not defined") {
				t.Errorf("stderr = %q", f.stderr)
			}
			// No gateway is asked: the flags are wrong before that.
			f.runner.HTTPClient = &http.Client{Transport: testRoundTripFunc(func(request *http.Request) (*http.Response, error) {
				t.Errorf("asked %s", request.URL)
				return jsonResponse(request, `{"data":[]}`), nil
			})}
			err := f.runner.Run(context.Background(), append(form, "--project-name", "p", "--worktree-base", "main", "--base-url=x"))
			if err == nil || err.Error() != "--worktree-base requires --worktree" {
				t.Errorf("err = %v", err)
			}
		})
	}
}

func TestRunHelpListsTheWorktreeFlags(t *testing.T) {
	for _, args := range [][]string{{"run", "codex", "--help"}, {"claude", "--help"}} {
		runner, out, _ := newTestRunner(t, nil)
		runOK(t, runner, args...)
		if !strings.Contains(out.String(), "[--worktree NAME [--worktree-base BRANCH]]") {
			t.Errorf("%v: %q", args, out)
		}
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
			want := flag[0] + " applies to the launcher only; remove it or the agent name"
			for _, args := range [][]string{{"claude"}, {"run", "claude"}} {
				err := f.runner.Run(context.Background(), append(slices.Clone(flag), args...))
				if err == nil || err.Error() != want {
					t.Errorf("%v: err = %v, want %q", args, err, want)
				}
			}
			if _, statErr := os.Stat(f.log); statErr == nil {
				t.Error("the agent ran")
			}
		})
	}
}
