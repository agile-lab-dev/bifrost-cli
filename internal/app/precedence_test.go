package app

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/maximhq/bifrost/cli/internal/config"
	"github.com/maximhq/bifrost/cli/internal/envvar"
	"github.com/maximhq/bifrost/cli/internal/secrets"
	"github.com/maximhq/bifrost/cli/internal/ui/tui"
	"github.com/zalando/go-keyring"
)

// contexts saves the current context home and another one, work.
func (f *runFixture) contexts() {
	f.saveState(&config.State{
		Profiles: []config.Profile{
			{ID: "home", BaseURL: "https://home.example", DefaultModel: "p/ctx"},
			{ID: "work", BaseURL: "https://work.example"},
		},
		LastProfileID: "home",
		Selections:    map[string]config.Selection{"home": {Harness: "codex"}, "work": {Harness: "codex"}},
	})
}

func (f *runFixture) read(path string) string {
	body, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		f.t.Fatal(err)
	}
	return string(body)
}

// AC-2: the variable, then the context default, then none.
func TestRunStartsWithTheResolvedModel(t *testing.T) {
	for _, test := range []struct{ env, context, want, source string }{
		{env: "p/env", context: "work", want: "p/env", source: envvar.Model},
		{env: "", context: "home", want: "p/ctx"},
		{env: "", context: "work", want: ""},
	} {
		f := newRunFixture(t, Options{ContextName: test.context})
		f.contexts()
		t.Setenv(envvar.Model, test.env)

		f.run()

		if got := f.configs[0]; got.Saved.Model != test.want || got.Sources.Model != test.source {
			t.Errorf("%+v: model = %q from %q", test, got.Saved.Model, got.Sources.Model)
		}
	}
}

// AC-3: a pick beats the variable until the launcher closes, and is saved.
func TestRunPickBeatsTheModelVariable(t *testing.T) {
	f := newRunFixture(t, Options{})
	f.contexts()
	t.Setenv(envvar.Model, "p/env")
	f.choosers = []chooserStep{pick(choice{model: "p/new"}), pick(choice{})}

	f.run()

	if len(f.specs) != 2 || f.specs[0].Model != "p/new" || f.specs[1].Model != "p/new" {
		t.Errorf("specs = %+v", f.specs)
	}
	if got := f.state().ProfileByID("home").DefaultModel; got != "p/new" {
		t.Errorf("default model = %q", got)
	}
}

// AC-4: an override that was not edited is not saved.
func TestRunSavesNoOverride(t *testing.T) {
	for _, exit := range []tui.Exit{tui.ExitLaunch, tui.ExitSave} {
		other := "https://other.example"
		f := newRunFixture(t, Options{ContextName: "home", BaseURL: &other})
		f.contexts()
		f.writeConfig(`{"base_url":"https://kept.example"}`)
		t.Setenv(envvar.Model, "p/env")
		t.Setenv(envvar.VirtualKey, "sk-bf-env")
		state, cfg := f.read(f.statePath()), f.read(f.configPath())
		f.choosers = []chooserStep{pick(choice{exit: exit})}

		f.run()

		if f.read(f.statePath()) != state || f.read(f.configPath()) != cfg {
			t.Errorf("exit %v: files changed: %s %s", exit, f.read(f.statePath()), f.read(f.configPath()))
		}
		if key, err := secrets.GetVirtualKey("home"); err != nil || key != "" {
			t.Errorf("keyring = %q, %v", key, err)
		}
		if got := f.configs[0].Saved; got.BaseURL != other || got.VirtualKey != "sk-bf-env" || got.Model != "p/env" {
			t.Errorf("chooser = %+v", got)
		}
	}
}

// AC-5: a pick in another context changes that context only.
func TestRunKeepsTheCurrentContext(t *testing.T) {
	f := newRunFixture(t, Options{ContextName: "work"})
	f.contexts()
	f.choosers = []chooserStep{pick(choice{model: "p/new"})}

	f.run()

	state := f.state()
	if state.LastProfileID != "home" || state.ProfileByID("home").DefaultModel != "p/ctx" || state.ProfileByID("work").DefaultModel != "p/new" {
		t.Errorf("state = %+v", state)
	}
	if got := f.read(f.configPath()); got != "" {
		t.Errorf("config.json = %s", got)
	}
	if len(f.specs) != 1 || f.specs[0].Context != "work" {
		t.Errorf("specs = %+v", f.specs)
	}
}

// AC-6
func TestRunRefusesAnUnknownContext(t *testing.T) {
	f := newRunFixture(t, Options{ContextName: "missing"})
	f.contexts()

	err := f.app.Run(context.Background())

	if err == nil || err.Error() != `context "missing" was not found; run 'bifrost context list'` {
		t.Errorf("Run() = %v", err)
	}
	if len(f.configs) != 0 {
		t.Error("the chooser opened")
	}
}

// AC-7: a URL without a context reads no keyring and saves nothing.
func TestRunWithAGatewayOnlySavesNothing(t *testing.T) {
	url := "https://other.example"
	f := newRunFixture(t, Options{BaseURL: &url})
	f.writeConfig(`{"base_url":"https://kept.example","virtual_key":"sk-bf-config"}`)
	keyring.MockInitWithError(os.ErrPermission)
	t.Cleanup(keyring.MockInit)
	f.store = nil // a read or write of a nil store is what must not happen
	cfg := f.read(f.configPath())
	f.choosers = []chooserStep{pick(choice{harness: "codex", model: "p/m"})}

	f.run()

	f.nothingPersisted()
	if f.read(f.configPath()) != cfg || f.errOut.Len() != 0 {
		t.Errorf("config = %s, stderr = %q", f.read(f.configPath()), f.errOut.String())
	}
	if !f.configs[0].SavesNothing {
		t.Error("the chooser offers to save")
	}
	if len(f.specs) != 1 || f.specs[0].Context != "" || f.specs[0].BaseURL != url || f.specs[0].Model != "p/m" {
		t.Errorf("specs = %+v", f.specs)
	}
}

// AC-8: an explicit URL gets the session; a typed one never does.
func TestRunSendsTheSessionToAnExplicitURLOnly(t *testing.T) {
	url := "https://other.example"
	f := newRunFixture(t, Options{ContextName: "home", BaseURL: &url})
	f.contexts()
	f.store["home:"+string(secrets.AgentToken)] = "ck-bf-agent-home"
	f.choosers = []chooserStep{func(cfg tui.ChooserConfig) (tui.ChooserResult, error) {
		cfg.CheckGateway(context.Background(), "https://typed.example", "")
		return tui.ChooserResult{Exit: tui.ExitDiscard}, nil
	}}

	f.run()

	if !slices.Contains(f.requests, "GET https://other.example/v1/models Bearer ck-bf-agent-home") {
		t.Errorf("requests = %v", f.requests)
	}
	for _, request := range f.requests {
		if strings.Contains(request, "typed.example") && strings.Contains(request, "ck-bf-agent-home") {
			t.Errorf("session sent to a typed URL: %s", request)
		}
	}
}

// AC-11: signing in replaces the exported key.
func TestRunSignInReplacesTheExportedKey(t *testing.T) {
	f := newRunFixture(t, Options{})
	f.contexts()
	f.idpConfigured = true
	t.Setenv(envvar.VirtualKey, "sk-bf-env")
	f.choosers = []chooserStep{
		pick(choice{exit: tui.ExitLogin}),
		pick(choice{harness: "claude"}),
	}

	f.run()

	if len(f.specs) != 1 || f.specs[0].AgentToken != "ck-bf-agent-new" || f.specs[0].VirtualKey != "" {
		t.Errorf("specs = %+v", f.specs)
	}
}

// AC-12: the project reaches the check, the model list and the agent.
func TestRunSendsTheProject(t *testing.T) {
	f := newRunFixture(t, Options{Project: config.Project{ID: "p1"}})
	f.contexts()
	f.choosers = []chooserStep{pick(choice{})}

	f.run()

	if len(f.specs) != 1 || f.specs[0].Project.ID != "p1" {
		t.Fatalf("specs = %+v", f.specs)
	}
	f.specs[0].Models("p/m")
	if len(f.projects) < 2 || slices.ContainsFunc(f.projects, func(got string) bool { return got != "home.example p1" }) {
		t.Errorf("projects = %v", f.projects)
	}
}

// AC-12: Antigravity takes no project, and nothing starts.
func TestRunRefusesAProjectForAntigravity(t *testing.T) {
	f := newRunFixture(t, Options{Project: config.Project{ID: "p1"}})
	f.contexts()
	f.choosers = []chooserStep{pick(choice{harness: "antigravity"})}

	f.run()

	if len(f.specs) != 0 || !strings.Contains(f.configs[1].Message, "project") {
		t.Errorf("specs = %+v, message = %q", f.specs, f.configs[1].Message)
	}
}
