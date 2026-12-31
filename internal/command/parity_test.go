package command

import (
	"context"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/maximhq/bifrost/cli/internal/config"
	"github.com/maximhq/bifrost/cli/internal/envvar"
	"github.com/maximhq/bifrost/cli/internal/harness"
	"github.com/maximhq/bifrost/cli/internal/mcp"
	cliruntime "github.com/maximhq/bifrost/cli/internal/runtime"
	"github.com/maximhq/bifrost/cli/internal/secrets"
	"github.com/maximhq/bifrost/cli/internal/testenv"
	"github.com/maximhq/bifrost/cli/internal/ui/tui"
	"github.com/zalando/go-keyring"
)

// resolved is what AC-1 compares.
type resolved struct {
	Model, BaseURL, VirtualKey, AgentToken, Context string
	Project                                         config.Project
	Dir                                             string
}

type parityCase struct {
	name   string
	flags  []string
	env    map[string]string
	stored map[secrets.Kind]string // in both contexts
	// noModel saves the contexts without a default model.
	noModel bool
}

// launchSpec runs args for agent in a fresh home and returns what would start,
// or nil when nothing would.
func (c parityCase) launchSpec(t *testing.T, agent string, args []string) *resolved {
	t.Helper()
	testenv.SetHome(t, t.TempDir())
	keyring.MockInit()
	t.Setenv(envvar.NoUpdateCheck, "1")
	for name, value := range c.env {
		t.Setenv(name, value)
	}
	runner, _, _ := newTestRunner(t, testRoundTripFunc(func(request *http.Request) (*http.Response, error) {
		return jsonResponse(request, `{"data":[{"id":"p/m"}]}`), nil
	}))
	runner.Secrets = secrets.Keyring{}
	// The temporary agent config is all that a launch writes here.
	temp := t.TempDir()
	t.Setenv("TMPDIR", temp)
	t.Setenv("TMP", temp)
	state := &config.State{
		Profiles: []config.Profile{
			{ID: "test", BaseURL: "https://gateway.example", DefaultModel: "p/ctx"},
			{ID: "work", BaseURL: "https://work.example", DefaultModel: "p/work"},
		},
		LastProfileID: "test",
		Selections:    map[string]config.Selection{"test": {Harness: agent}, "work": {Harness: agent}},
	}
	if c.noModel {
		for i := range state.Profiles {
			state.Profiles[i].DefaultModel = ""
		}
	}
	if err := config.SaveState(runner.StatePath, state); err != nil {
		t.Fatal(err)
	}
	for _, profile := range state.Profiles {
		for kind, value := range c.stored {
			if err := secrets.Set(profile.ID, kind, value); err != nil {
				t.Fatal(err)
			}
		}
	}
	var got *resolved
	runner.runSession = func(ctx context.Context, _, _ io.Writer, spec cliruntime.LaunchSpec) error {
		got = &resolved{spec.Model, spec.BaseURL, spec.VirtualKey, spec.AgentToken, spec.Context, spec.Project, spec.Dir}
		c.checkNoStoredCredential(ctx, t, temp, spec)
		return nil
	}
	starts := 0
	runner.chooser = func(cfg tui.ChooserConfig) (tui.ChooserResult, error) {
		if starts++; starts > 1 {
			return tui.ChooserResult{Exit: tui.ExitDiscard}, nil
		}
		result := tui.ChooserResult{Exit: tui.ExitLaunch}
		if cfg.Saved.Harness != agent {
			result.Edits.Harness = &agent // without a context none is saved
		}
		return result, nil
	}
	_ = runner.Run(context.Background(), args) // a refusal starts nothing
	return got
}

// checkNoStoredCredential prepares the agent's command and looks for a stored
// credential in its arguments, its environment and its temporary config.
func (c parityCase) checkNoStoredCredential(ctx context.Context, t *testing.T, temp string, spec cliruntime.LaunchSpec) {
	t.Helper()
	prepared, err := cliruntime.PrepareCommand(ctx, spec)
	if err != nil {
		t.Errorf("prepare: %v", err)
		return
	}
	defer prepared.Cleanup()
	seen := strings.Join(append(prepared.Cmd.Args, prepared.Cmd.Env...), "\n")
	err = filepath.WalkDir(temp, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.Type().IsRegular() {
			return err
		}
		body, err := os.ReadFile(path)
		seen += "\n" + string(body)
		return err
	})
	if err != nil {
		t.Errorf("read the temporary config: %v", err)
	}
	for _, value := range c.stored {
		if strings.Contains(seen, value) {
			t.Errorf("the agent got the stored credential %q", value)
		}
	}
}

// AC-1: the launcher, the alias and run resolve the same, for every agent.
func TestEveryPathResolvesTheSame(t *testing.T) {
	if mcp.Managed() {
		t.Skip("this machine has a managed-mcp.json")
	}
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	useWorktree(t, "w")
	stubAgents(t)
	// Behind the stubs, which shadow any agent installed beside git.
	t.Setenv("PATH", os.Getenv("PATH")+string(os.PathListSeparator)+filepath.Dir(git))
	key := map[secrets.Kind]string{secrets.VirtualKey: "sk-bf-stored"}
	both := map[secrets.Kind]string{secrets.VirtualKey: "sk-bf-stored", secrets.AgentToken: "ck-bf-agent-stored"}
	session := map[secrets.Kind]string{secrets.AgentToken: "ck-bf-agent-stored"}
	for _, test := range []parityCase{
		{name: "stored key", stored: key},
		{name: "stored session", stored: session},
		{name: "stored key without a model", stored: key, noModel: true},
		{name: "stored session without a model", stored: session, noModel: true},
		{name: "worktree", stored: key, flags: []string{"--worktree", "w"}},
		{name: "stored session and key", stored: both},
		{name: "exported key over session", stored: session, env: map[string]string{envvar.VirtualKey: "sk-bf-env"}},
		{name: "both exported", env: map[string]string{envvar.VirtualKey: "sk-bf-env", envvar.AgentToken: "ck-bf-agent-env"}},
		{name: "model variable", stored: key, env: map[string]string{envvar.Model: "p/env"}},
		{name: "context flag", stored: both, flags: []string{"--context", "work"}},
		{name: "context variable", stored: both, env: map[string]string{envvar.Context: "work"}},
		{name: "project ID", stored: key, flags: []string{"--project-id", "p1"}},
		{name: "project name", stored: key, flags: []string{"--project-name=team"}},
	} {
		for _, id := range harness.IDs() {
			if test.noModel && (id == "pi" || id == "copilot") {
				continue // they start with a model only
			}
			t.Run(test.name+"/"+id, func(t *testing.T) {
				launcher := test.launchSpec(t, id, test.flags)
				alias := test.launchSpec(t, id, append(slices.Clone(test.flags), id))
				run := test.launchSpec(t, id, append(slices.Clone(test.flags), "run", id))
				if !reflect.DeepEqual(launcher, alias) || !reflect.DeepEqual(alias, run) {
					t.Errorf("launcher = %+v\nalias = %+v\nrun = %+v", launcher, alias, run)
				}
				if alias == nil {
					t.Error("nothing started")
				}
			})
		}
	}
}

// useWorktree makes a repository with the worktree name the current directory.
// The launcher takes no stub for git.
func useWorktree(t *testing.T, name string) {
	t.Helper()
	t.Chdir(t.TempDir())
	for _, args := range [][]string{
		{"init", "--quiet"},
		{"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false", "commit", "--quiet", "--allow-empty", "-m", "init"},
		{"worktree", "add", "--quiet", ".worktrees/" + name, "-b", name},
	} {
		if out, err := exec.CommandContext(t.Context(), "git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
}
