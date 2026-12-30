package command

import (
	"context"
	"io"
	"net/http"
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
}

type parityCase struct {
	name   string
	flags  []string
	env    map[string]string
	stored map[secrets.Kind]string // in both contexts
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
	state := &config.State{
		Profiles: []config.Profile{
			{ID: "test", BaseURL: "https://gateway.example", DefaultModel: "p/ctx"},
			{ID: "work", BaseURL: "https://work.example", DefaultModel: "p/work"},
		},
		LastProfileID: "test",
		Selections:    map[string]config.Selection{"test": {Harness: agent}, "work": {Harness: agent}},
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
	runner.runSession = func(_ context.Context, _, _ io.Writer, spec cliruntime.LaunchSpec) error {
		got = &resolved{spec.Model, spec.BaseURL, spec.VirtualKey, spec.AgentToken, spec.Context, spec.Project}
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

// AC-1: the launcher, the alias and run resolve the same, for every agent.
func TestEveryPathResolvesTheSame(t *testing.T) {
	if mcp.Managed() {
		t.Skip("this machine has a managed-mcp.json")
	}
	stubAgents(t)
	key := map[secrets.Kind]string{secrets.VirtualKey: "sk-bf-stored"}
	both := map[secrets.Kind]string{secrets.VirtualKey: "sk-bf-stored", secrets.AgentToken: "ck-bf-agent-stored"}
	session := map[secrets.Kind]string{secrets.AgentToken: "ck-bf-agent-stored"}
	for _, test := range []parityCase{
		{name: "stored key", stored: key},
		{name: "stored session and key", stored: both},
		{name: "exported key over session", stored: session, env: map[string]string{envvar.VirtualKey: "sk-bf-env"}},
		{name: "both exported", env: map[string]string{envvar.VirtualKey: "sk-bf-env", envvar.AgentToken: "ck-bf-agent-env"}},
		{name: "model variable", stored: key, env: map[string]string{envvar.Model: "p/env"}},
		{name: "context flag", stored: both, flags: []string{"--context", "work"}},
		{name: "context variable and URL", stored: both, env: map[string]string{envvar.Context: "work", envvar.BaseURL: "https://env.example"}},
		{name: "context and URL flags", stored: key, flags: []string{"--context=work", "--base-url=https://flag.example"}},
		{name: "URL alone", stored: both, flags: []string{"--base-url=https://flag.example"}, env: map[string]string{envvar.VirtualKey: "sk-bf-env"}},
		{name: "URL variable alone", stored: both, env: map[string]string{envvar.BaseURL: "https://env.example", envvar.VirtualKey: "sk-bf-env"}},
		{name: "project ID", stored: key, flags: []string{"--project-id", "p1"}},
		{name: "project name", stored: key, flags: []string{"--project-name=team"}},
	} {
		for _, id := range harness.IDs() {
			t.Run(test.name+"/"+id, func(t *testing.T) {
				launcher := test.launchSpec(t, id, test.flags)
				alias := test.launchSpec(t, id, append(slices.Clone(test.flags), id))
				run := test.launchSpec(t, id, append(slices.Clone(test.flags), "run", id))
				if !reflect.DeepEqual(launcher, alias) || !reflect.DeepEqual(alias, run) {
					t.Errorf("launcher = %+v\nalias = %+v\nrun = %+v", launcher, alias, run)
				}
				// Only a project on Antigravity is refused here.
				refused := id == "antigravity" && strings.HasPrefix(test.name, "project")
				if (alias == nil) != refused {
					t.Errorf("started = %t", alias != nil)
				}
			})
		}
	}
}
