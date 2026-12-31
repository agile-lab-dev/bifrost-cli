package app

import (
	"context"
	"errors"
	"io"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/maximhq/bifrost/cli/internal/config"
	"github.com/maximhq/bifrost/cli/internal/harness"
	cliruntime "github.com/maximhq/bifrost/cli/internal/runtime"
	"github.com/maximhq/bifrost/cli/internal/secrets"
	"github.com/maximhq/bifrost/cli/internal/ui/tui"
	"github.com/zalando/go-keyring"
)

func TestRunQuitFromFirstChooser(t *testing.T) {
	f := newRunFixture(t, Options{})
	f.uninstallAll()
	f.writeConfig(`{"base_url":" https://gw.example ","default_harness":" codex ","default_model":" p/m "}`)

	f.run()

	f.wantCalls(checked, "chooser")
	f.nothingPersisted()
	// Quitting clears the screen and prints nothing else.
	if f.out.String() != "\x1b[2J\x1b[H" || f.errOut.Len() != 0 {
		t.Errorf("output = %q, %q", f.out.String(), f.errOut.String())
	}
	got := f.configs[0]
	if got.FetchModels == nil || got.OpenBrowser == nil || got.CheckGateway == nil {
		t.Error("chooser callbacks differ")
	}
	var ids []string
	for _, option := range got.Harnesses {
		ids = append(ids, option.ID)
		h, _ := harness.Get(option.ID)
		want := tui.HarnessOption{
			ID: h.ID, Label: h.Label, Version: "not-installed",
			SupportsModelOverride: h.RunArgsForMod != nil || h.ModelEnv != "" || h.PreLaunch != nil,
		}
		if option != want {
			t.Errorf("harness option = %+v, want %+v", option, want)
		}
	}
	if !slices.Equal(ids, harness.IDs()) {
		t.Errorf("harnesses = %v", ids)
	}
	got.Harnesses, got.FetchModels, got.OpenBrowser, got.CheckGateway, got.Worktree = nil, nil, nil, nil, nil
	got.DetectVersions, got.AwaitUpdate = nil, nil
	want := tui.ChooserConfig{
		Version: "v1.0.0", Commit: "abc123", ConfigSrc: f.configPath(),
		Saved: tui.Selection{BaseURL: testGateway, Harness: "codex"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("chooser config = %+v, want %+v", got, want)
	}
}

func TestRunWithoutConfigFile(t *testing.T) {
	f := newRunFixture(t, Options{})
	f.run()
	got := f.configs[0]
	if got.ConfigSrc != "none" || got.Saved.BaseURL != "" || got.Saved.Harness != "" || got.Saved.Model != "" {
		t.Errorf("chooser config = %+v", got)
	}
	// Without a gateway URL there is nothing to discover.
	if len(f.requests) != 0 {
		t.Errorf("requests = %v", f.requests)
	}
}

func TestRunMovesConfigVirtualKeyToKeyring(t *testing.T) {
	f := newRunFixture(t, Options{})
	f.writeConfig(`{"base_url":"https://gw.example","virtual_key":"  sk-bf-config  ","default_model":"p/m"}`)

	f.run()

	if got := f.keyringKey(); got != "sk-bf-config" {
		t.Errorf("keyring virtual key = %q", got)
	}
	if got := f.configs[0].Saved.VirtualKey; got != "sk-bf-config" {
		t.Errorf("chooser virtual key = %q", got)
	}
	if got := f.config(); got.VirtualKey != "" || got.BaseURL != testGateway {
		t.Errorf("config = %+v", got)
	}
}

// The key is in the keyring by then, so a config that cannot be rewritten is not fatal.
func TestRunWarnsWhenMigratedConfigCannotBeSaved(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs a directory the test cannot write to")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	f := newRunFixture(t, Options{Config: path})
	f.writeFile(path, `{"virtual_key":"sk-bf-config"}`)
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })

	f.run()

	if !strings.HasPrefix(f.errOut.String(), "warning: save config after key migration: ") {
		t.Errorf("stderr = %q", f.errOut.String())
	}
	f.wantCalls(checked, "chooser")
}

func TestRunKeepsKeyringVirtualKeyOverConfig(t *testing.T) {
	f := newRunFixture(t, Options{})
	f.writeConfig(`{"virtual_key":"sk-bf-config"}`)
	if err := secrets.SetVirtualKey("default", "sk-bf-keyring"); err != nil {
		t.Fatal(err)
	}

	f.run()

	if got := f.configs[0].Saved.VirtualKey; got != "sk-bf-keyring" {
		t.Errorf("chooser virtual key = %q", got)
	}
	if got := f.config().VirtualKey; got != "sk-bf-config" {
		t.Errorf("config virtual key = %q, want it left in place", got)
	}
}

func TestRunWarnsWhenKeyringFails(t *testing.T) {
	f := newRunFixture(t, Options{})
	f.writeConfig(`{"virtual_key":"sk-bf-config"}`)
	keyring.MockInitWithError(errors.New("keyring locked"))
	t.Cleanup(keyring.MockInit)

	f.run()

	if got := strings.Count(f.errOut.String(), "warning: "); got != 1 || !strings.Contains(f.errOut.String(), "keyring locked") {
		t.Errorf("stderr = %q, want one warning: nothing is written over an unread key", f.errOut.String())
	}
	if got := f.configs[0].Saved.VirtualKey; got != "" {
		t.Errorf("chooser virtual key = %q", got)
	}
	if got := f.config().VirtualKey; got != "sk-bf-config" {
		t.Errorf("config virtual key = %q, want it kept until it is stored", got)
	}
}

func TestRunResumesSavedSelectionUnlessDisabled(t *testing.T) {
	for _, noResume := range []bool{false, true} {
		f := newRunFixture(t, Options{NoResume: noResume})
		f.writeConfig(`{"base_url":"https://config.example","default_harness":"opencode","default_model":"p/default"}`)
		f.saveState(&config.State{
			Profiles: []config.Profile{
				{ID: "default", BaseURL: "https://default.example", DefaultModel: "p/default"},
				{ID: "work", BaseURL: "https://work.example", DefaultModel: "p/work", ClaudeModels: map[string]string{"opus": "p/o"}},
			},
			LastProfileID: "work",
			Selections: map[string]config.Selection{
				"default": {Harness: "pi"}, "work": {Harness: "codex"},
			},
		})

		f.run()

		got := f.configs[0]
		want := []string{"https://work.example", "codex", "p/work", "p/o"}
		if noResume {
			want = []string{"https://default.example", "opencode", "p/default", ""}
		}
		if have := []string{got.Saved.BaseURL, got.Saved.Harness, got.Saved.Model, got.Saved.ClaudeModels["opus"]}; !slices.Equal(have, want) {
			t.Errorf("noResume=%t: chooser = %v, want %v", noResume, have, want)
		}
	}
}

func TestRunLaunchesAndReturnsToChooser(t *testing.T) {
	f := newRunFixture(t, Options{})
	f.writeConfig(`{"base_url":"https://gw.example"}`)
	f.sessions = []error{nil, errors.New("exit status 3")}
	step := pick(choice{baseURL: testGateway, virtualKey: "sk-bf-vk", harness: "codex", model: "p/m"})
	f.choosers = []chooserStep{step, step}
	var saved config.Selection
	attach := f.app.attachMCP
	f.app.attachMCP = func(ctx context.Context, out, errOut io.Writer, h harness.Harness, baseURL, vk, dir string) bool {
		// Preferences are saved first, so a slow or failing attach cannot lose them.
		if f.state().Selections["default"].Harness != h.ID {
			t.Error("MCP attached before the selection was saved")
		}
		return attach(ctx, out, errOut, h, baseURL, vk, dir)
	}
	run := f.app.runInteractive
	f.app.runInteractive = func(ctx context.Context, out, errOut io.Writer, spec cliruntime.LaunchSpec) error {
		saved = f.state().Selections["default"] // preferences are saved before launch
		return run(ctx, out, errOut, spec)
	}

	f.run()

	f.wantCalls(checked,
		"chooser", `attachMCP codex https://gw.example "sk-bf-vk" `, "run codex",
		"chooser", `attachMCP codex https://gw.example "sk-bf-vk" `, "run codex",
		"chooser")
	codex, _ := harness.Get("codex")
	spec := f.specs[0]
	if spec.Harness.ID != codex.ID || spec.Harness.Binary != codex.Binary {
		t.Errorf("harness = %+v", spec.Harness)
	}
	spec.Harness, spec.Models = harness.Harness{}, nil // funcs do not compare
	want := cliruntime.LaunchSpec{
		BaseURL: testGateway, VirtualKey: "sk-bf-vk", Context: "default", StatePath: f.statePath(),
		Model: "p/m",
	}
	if !reflect.DeepEqual(spec, want) {
		t.Errorf("launch spec = %+v, want %+v", spec, want)
	}
	if saved != (config.Selection{Harness: "codex"}) {
		t.Errorf("selection at launch = %+v", saved)
	}
	state := f.state()
	if state.LastProfileID != "default" || state.ProfileByID("default").BaseURL != testGateway {
		t.Errorf("state = %+v", state)
	}
	if got := f.config(); got.BaseURL != testGateway || got.DefaultHarness != "codex" || got.VirtualKey != "" {
		t.Errorf("config = %+v", got)
	}
	if got := f.keyringKey(); got != "sk-bf-vk" {
		t.Errorf("keyring virtual key = %q", got)
	}

	for index, message := range []string{"", "", "exit status 3"} {
		got := f.configs[index]
		if got.Message != message || got.AfterSession != (index > 0) {
			t.Errorf("chooser %d: message = %q, after session = %t", index, got.Message, got.AfterSession)
		}
		if index == 0 {
			continue
		}
		if have := []string{got.Saved.BaseURL, got.Saved.VirtualKey, got.Saved.Harness, got.Saved.Model}; !slices.Equal(have, []string{testGateway, "sk-bf-vk", "codex", "p/m"}) {
			t.Errorf("chooser %d = %v", index, have)
		}
	}
}

// A later successful session clears the error of the one before.
func TestRunClearsSessionErrorAfterSuccess(t *testing.T) {
	f := newRunFixture(t, Options{})
	f.writeConfig(`{"base_url":"https://gw.example"}`)
	f.sessions = []error{errors.New("exit status 3"), nil}
	step := pick(choice{harness: "codex"})
	f.choosers = []chooserStep{step, step}

	f.run()

	got := []string{f.configs[1].Message, f.configs[2].Message}
	if !slices.Equal(got, []string{"exit status 3", ""}) {
		t.Errorf("messages = %q", got)
	}
}

// Role models saved by another command show up in the next chooser.
func TestRunReloadsClaudeModelsForEachChooser(t *testing.T) {
	f := newRunFixture(t, Options{})
	f.writeConfig(`{"base_url":"https://gw.example"}`)
	f.choosers = []chooserStep{pick(choice{harness: "codex"})}
	f.app.runInteractive = func(context.Context, io.Writer, io.Writer, cliruntime.LaunchSpec) error {
		state := f.state()
		state.ProfileByID("default").ClaudeModels = map[string]string{"opus": "p/o"}
		f.saveState(state)
		return nil
	}

	f.run()

	if got := f.configs[1].Saved.ClaudeModels["opus"]; got != "p/o" {
		t.Errorf("next chooser role = %q", got)
	}
}

// The Enterprise SSO bearer goes to the profile's gateway, never to an edited URL.
func TestRunKeepsSessionFromEditedGatewayURL(t *testing.T) {
	f := newRunFixture(t, Options{})
	signedIn(t, f)
	f.choosers = []chooserStep{func(cfg tui.ChooserConfig) (tui.ChooserResult, error) {
		for _, baseURL := range []string{testGateway, "https://other.example"} {
			if _, err := cfg.FetchModels(context.Background(), baseURL, "", cfg.Saved.Project); err != nil {
				t.Errorf("FetchModels(%q) = %v", baseURL, err)
			}
		}
		return tui.ChooserResult{Exit: tui.ExitDiscard}, nil
	}}

	f.run()

	// A request line ends with its Authorization header.
	for _, want := range []string{
		"GET https://gw.example/v1/models Bearer ck-bf-agent-old",
		"GET https://other.example/v1/models ",
	} {
		if !slices.Contains(f.requests, want) {
			t.Errorf("requests = %q, want %q", f.requests, want)
		}
	}
}

// Role model edits are stored on the way out, on top of what is on disk by then.
func TestRunSavesClaudeModelEdits(t *testing.T) {
	f := newRunFixture(t, Options{})
	f.saveState(&config.State{Profiles: []config.Profile{{
		ID: "default", BaseURL: testGateway, ClaudeModels: map[string]string{"opus": "p/old", "sonnet": "p/s"},
	}}})
	f.choosers = []chooserStep{func(cfg tui.ChooserConfig) (tui.ChooserResult, error) {
		state := f.state()
		state.ProfileByID("default").ClaudeModels["haiku"] = "p/h" // set by another command meanwhile
		f.saveState(state)
		return pick(choice{harness: "claude", model: "p/m", claudeModels: map[string]string{"opus": "p/o", "sonnet": ""}})(cfg)
	}}

	f.run()

	want := map[string]string{"opus": "p/o", "haiku": "p/h"}
	for place, got := range map[string]map[string]string{
		"saved": f.state().ProfileByID("default").ClaudeModels, "launch": f.specs[0].ClaudeModels, "next chooser": f.configs[1].Saved.ClaudeModels,
	} {
		if !maps.Equal(got, want) {
			t.Errorf("%s roles = %v, want %v", place, got, want)
		}
	}
}

func TestRunReturnsChooserErrors(t *testing.T) {
	broken := errors.New("chooser broke")
	for name, test := range map[string]struct {
		result tui.ChooserResult
		err    error
		want   error
	}{
		"failure": {err: broken, want: broken},
	} {
		t.Run(name, func(t *testing.T) {
			f := newRunFixture(t, Options{})
			f.choosers = []chooserStep{func(tui.ChooserConfig) (tui.ChooserResult, error) { return test.result, test.err }}
			if err := f.app.Run(context.Background()); !errors.Is(err, test.want) {
				t.Fatalf("Run() = %v, want %v", err, test.want)
			}
			f.wantCalls(checked, "chooser")
			f.nothingPersisted()
		})
	}
}

func TestRunReturnsLoadErrors(t *testing.T) {
	for name, path := range map[string]func(*runFixture) string{
		"state":  (*runFixture).statePath,
		"config": (*runFixture).configPath,
	} {
		t.Run(name, func(t *testing.T) {
			f := newRunFixture(t, Options{})
			f.writeFile(path(f), "{broken")
			err := f.app.Run(context.Background())
			if err == nil || !strings.Contains(err.Error(), "parse "+name) {
				t.Fatalf("Run() = %v", err)
			}
			f.wantCalls()
		})
	}
}

func TestRunRejectsUnknownHarness(t *testing.T) {
	f := newRunFixture(t, Options{})
	f.choosers = []chooserStep{pick(choice{harness: "codex"}), pick(choice{harness: "nope"})}

	f.run()

	f.wantCalls(checked, "chooser", `attachMCP codex https://gw.example "" `, "run codex", "chooser", "chooser")
	if got := f.configs[2]; got.Message != "invalid harness selected" || got.AfterSession {
		t.Errorf("message = %q, after session = %t", got.Message, got.AfterSession)
	}
}

func TestRunInstallsMissingHarness(t *testing.T) {
	const command = "npm install -g @anthropic-ai/claude-code"
	for _, test := range []struct {
		name    string
		harness string
		confirm bool
		npm     error
		install error
		onPath  bool
		calls   []string
		message string
		out     string
	}{
		{name: "declined", harness: "claude", calls: []string{"confirm"}, message: "Claude Code installation skipped"},
		{
			name: "no npm", harness: "claude", confirm: true, npm: errors.New("npm not found"),
			calls: []string{"confirm", "npm"}, message: "npm not found",
		},
		{
			name: "install fails", harness: "claude", confirm: true, install: errors.New("install Claude Code: exit 1"),
			calls: []string{"confirm", "npm", "install claude"}, message: "install Claude Code: exit 1",
			out: "\nInstalling Claude Code...\n",
		},
		{
			name: "not on path", harness: "claude", confirm: true,
			calls: []string{"confirm", "npm", "install claude"}, message: "Claude Code installed but binary still not in PATH",
			out: "\nInstalling Claude Code...\n",
		},
		{
			name: "installed", harness: "claude", confirm: true, onPath: true,
			calls: []string{"confirm", "npm", "install claude"}, message: "Claude Code installed successfully",
			out: "\nInstalling Claude Code...\n",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := newRunFixture(t, Options{})
			f.uninstallAll()
			f.install("codex")
			// The first session shows that installing keeps the chooser "after a session".
			f.choosers = []chooserStep{
				pick(choice{harness: "codex"}),
				pick(choice{harness: test.harness, exit: tui.ExitInstall}),
			}
			f.app.confirmInstall = func(label, cmd string) (bool, error) {
				f.call("confirm")
				if label != "Claude Code" || cmd != command {
					t.Errorf("confirm(%q, %q)", label, cmd)
				}
				return test.confirm, nil
			}
			f.app.ensureNPM = func() error {
				f.call("npm")
				return test.npm
			}
			f.app.runInstall = func(_ context.Context, out, errOut io.Writer, h harness.Harness) error {
				f.writers(out, errOut)
				f.call("install %s", h.ID)
				if test.onPath {
					f.install(h.Binary)
				}
				return test.install
			}

			f.run()

			want := append([]string{checked, "chooser", `attachMCP codex https://gw.example "" `, "run codex", "chooser"}, test.calls...)
			f.wantCalls(append(want, "chooser")...)
			got := f.configs[2]
			if got.Message != test.message || !got.AfterSession {
				t.Errorf("message = %q, after session = %t, want %q, true", got.Message, got.AfterSession, test.message)
			}
			// The run ends by quitting, which clears the screen.
			if want := test.out + "\x1b[2J\x1b[H"; f.out.String() != want {
				t.Errorf("stdout = %q, want %q", f.out.String(), want)
			}
			index := slices.IndexFunc(got.Harnesses, func(o tui.HarnessOption) bool { return o.ID == test.harness })
			if got.Harnesses[index].Installed != test.onPath {
				t.Errorf("installed = %t", got.Harnesses[index].Installed)
			}
			// Installing saves the choice, like every exit but discard.
			if selection := f.state().Selections["default"]; selection.Harness != test.harness {
				t.Errorf("selection = %+v", selection)
			}
		})
	}
}

// Start refuses an older OpenCode before it creates a worktree.
func TestRunDoesNotStartAnOlderOpenCode(t *testing.T) {
	f := newRunFixture(t, Options{Worktree: "w"})
	script := "#!/bin/sh\necho 1.19.6\n"
	if runtime.GOOS == "windows" {
		script = "@echo 1.19.6\r\n"
	}
	f.installScript("opencode", script)
	f.writeConfig(`{"base_url":"https://gw.example"}`)
	flow := &worktreeFlow{}
	f.withWorktreeFlow(flow)
	f.choosers = []chooserStep{pick(choice{harness: "opencode"})}

	f.run()

	if len(f.specs) != 0 || len(flow.created) != 0 {
		t.Errorf("sessions = %d, worktrees = %v, want neither", len(f.specs), flow.created)
	}
	if got := f.configs[len(f.configs)-1].Message; !strings.Contains(got, "1.19.6") || !strings.Contains(got, "2.6.0") {
		t.Errorf("message = %q", got)
	}
}

// The launcher offers OpenCode 2 with its install script allowed.
func TestRunInstallsOpenCode(t *testing.T) {
	f := newRunFixture(t, Options{})
	f.uninstallAll()
	f.writeConfig(`{"base_url":"https://gw.example"}`)
	var offered string
	f.app.confirmInstall = func(_, command string) (bool, error) {
		offered = command
		return false, nil
	}
	f.choosers = []chooserStep{pick(choice{harness: "opencode"})}

	f.run()

	if offered != "npm install -g --allow-scripts=@opencode/cli @opencode/cli" {
		t.Errorf("offered %q", offered)
	}
}

func TestRunReturnsInstallPromptError(t *testing.T) {
	f := newRunFixture(t, Options{})
	broken := errors.New("no terminal")
	f.choosers = []chooserStep{pick(choice{harness: "claude", exit: tui.ExitInstall})}
	f.app.confirmInstall = func(string, string) (bool, error) { return false, broken }
	if err := f.app.Run(context.Background()); !errors.Is(err, broken) {
		t.Fatalf("Run() = %v", err)
	}
}

// An installation request still carries what the user had chosen.
func TestRunKeepsChoicesAcrossInstallRequest(t *testing.T) {
	f := newRunFixture(t, Options{})
	f.writeConfig(`{"base_url":"https://gw.example"}`)
	f.choosers = []chooserStep{pick(choice{
		harness: "claude", model: "p/m", virtualKey: "sk-bf-vk", exit: tui.ExitInstall,
	})}
	f.app.confirmInstall = func(string, string) (bool, error) { return false, nil }

	f.run()

	want := []string{testGateway, "sk-bf-vk", "claude", "p/m"}
	if got := chooserValues(f.configs[1]); !slices.Equal(got, want) {
		t.Errorf("next chooser = %q, want %q", got, want)
	}
}

// chooserValues are the choices a chooser opens with.
func chooserValues(c tui.ChooserConfig) []string {
	return []string{c.Saved.BaseURL, c.Saved.VirtualKey, c.Saved.Harness, c.Saved.Model}
}

// signedIn stores an SSO session for the default profile at testGateway.
func signedIn(t *testing.T, f *runFixture) {
	t.Helper()
	f.writeConfig(`{"base_url":"https://gw.example"}`)
	f.store["default:agent-token"] = "ck-bf-agent-old"
	f.store["default:agent-refresh-token"] = "refresh-old"
	f.store["default:agent-user"] = `{"email":"dev@example.com"}`
}

func TestRunChangesGatewayURL(t *testing.T) {
	const logout = "POST https://gw.example/api/agent/auth/logout Bearer ck-bf-agent-old"
	for _, test := range []struct {
		name    string
		status  int
		warning string
	}{
		{name: "revoked", status: http.StatusOK},
		{name: "revocation fails", status: http.StatusInternalServerError, warning: "warning: local session removed; gateway logout failed: "},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := newRunFixture(t, Options{})
			signedIn(t, f)
			f.logoutStatus = test.status
			f.choosers = []chooserStep{pick(choice{baseURL: "https://new.example", harness: "codex"})}

			f.run()

			f.wantCalls(checked, "chooser", `attachMCP codex https://new.example "" `, "run codex", "chooser")
			if !slices.Contains(f.requests, logout) {
				t.Errorf("requests = %v", f.requests)
			}
			if len(f.store) != 0 {
				t.Errorf("session kept: %v", f.store)
			}
			if got := f.specs[0]; got.BaseURL != "https://new.example" || got.AgentToken != "" {
				t.Errorf("launch spec = %+v", got)
			}
			if got := f.state().ProfileByID("default").BaseURL; got != "https://new.example" {
				t.Errorf("saved URL = %q", got)
			}
			if !slices.Contains(f.requests, "GET https://new.example/api/agent/auth/status ") {
				t.Errorf("SSO not discovered on the new URL: %q", f.requests)
			}
			if stderr := f.errOut.String(); !strings.HasPrefix(stderr, test.warning) || (test.warning == "") != (stderr == "") {
				t.Errorf("stderr = %q", stderr)
			}
		})
	}
}

func TestRunKeepsGatewayURLWhenSessionCannotBeCleared(t *testing.T) {
	f := newRunFixture(t, Options{})
	signedIn(t, f)
	f.app.sessionStore = failingDeleteSessionStore{testSessionStore: f.store}
	f.choosers = []chooserStep{
		pick(choice{harness: "codex"}),
		pick(choice{baseURL: "https://new.example", harness: "pi"}),
	}

	f.run()

	f.wantCalls(checked, "chooser", `attachMCP codex https://gw.example "" `, "run codex", "chooser", "chooser")
	got := f.configs[2]
	if got.Message != "Changes not saved: change gateway URL: keyring delete failed" || got.AfterSession {
		t.Errorf("message = %q, after session = %t", got.Message, got.AfterSession)
	}
	if got.Saved.BaseURL != testGateway || got.Saved.Harness != "codex" || f.state().ProfileByID("default").BaseURL != testGateway {
		t.Errorf("chooser = %+v", got)
	}
}

func TestRunSignsInWithEnterpriseSSO(t *testing.T) {
	for user, message := range map[string]string{
		`{"email":"dev@example.com"}`: "Signed in with Enterprise SSO as dev@example.com",
		`{}`:                          "Signed in with Enterprise SSO",
	} {
		f := newRunFixture(t, Options{})
		f.writeConfig(`{"base_url":"https://gw.example"}`)
		f.idpConfigured, f.userJSON = true, user
		f.choosers = []chooserStep{pick(choice{harness: "codex", model: "p/m", virtualKey: "sk-bf-vk", exit: tui.ExitLogin})}
		// Choices are saved before sign-in, which can be slow or fail.
		f.app.openBrowser = func(target string) error {
			if f.state().Selections["default"] != (config.Selection{Harness: "codex"}) {
				t.Error("browser opened before the selection was saved")
			}
			return f.browse(target)
		}

		f.run()

		f.wantCalls(checked, "chooser", "openBrowser", "chooser")
		if f.store["default:agent-token"] != "ck-bf-agent-new" || f.store["default:agent-refresh-token"] != "refresh-new" {
			t.Errorf("store = %v", f.store)
		}
		if f.state().Selections["default"] != (config.Selection{Harness: "codex"}) || f.keyringKey() != "sk-bf-vk" {
			t.Errorf("preferences = %+v", f.state())
		}
		got := f.configs[1]
		if got.Message != message || got.AfterSession || !got.AgentSignedIn || !got.EnterpriseSSOAvailable {
			t.Errorf("chooser = %+v, want message %q", got, message)
		}
		identity := ""
		if strings.HasSuffix(message, "dev@example.com") {
			identity = "dev@example.com"
		}
		if got.AgentIdentity != identity {
			t.Errorf("identity = %q", got.AgentIdentity)
		}
		for _, line := range []string{
			"Opening your browser to sign in to Bifrost...\n",
			"If the browser does not open, use this URL:\nhttps://gw.example/api/agent/auth/authorize?",
			"Over SSH or in a container? Run 'bifrost auth login' to paste the redirected address instead.\nWaiting for authentication...\n",
		} {
			if !strings.Contains(f.errOut.String(), line) {
				t.Errorf("stderr = %q, want %q", f.errOut.String(), line)
			}
		}
	}
}

func TestRunReportsFailedSignIn(t *testing.T) {
	for name, message := range map[string]string{
		"":     "Enterprise SSO sign-in failed: browser SSO is not enabled on this gateway",
		"port": `Enterprise SSO sign-in failed: BIFROST_CALLBACK_PORT: invalid callback port "port": must be a number from 1 to 65535`,
	} {
		f := newRunFixture(t, Options{})
		t.Setenv("BIFROST_CALLBACK_PORT", name)
		f.choosers = []chooserStep{
			pick(choice{harness: "codex"}),
			pick(choice{harness: "codex", exit: tui.ExitLogin}),
		}

		f.run()

		if got := f.configs[2]; got.Message != message || got.AfterSession {
			t.Errorf("message = %q, after session = %t, want %q", got.Message, got.AfterSession, message)
		}
		if len(f.specs) != 1 || len(f.store) != 0 {
			t.Errorf("specs = %d, store = %v", len(f.specs), f.store)
		}
	}
}

func TestRunSignsOutOfEnterpriseSSO(t *testing.T) {
	for _, test := range []struct {
		name    string
		status  int
		message string
	}{
		{name: "revoked", status: http.StatusOK, message: "Signed out of Enterprise SSO"},
		{name: "revocation fails", status: http.StatusInternalServerError, message: "local session removed; gateway logout failed: "},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := newRunFixture(t, Options{})
			signedIn(t, f)
			f.logoutStatus = test.status
			f.choosers = []chooserStep{pick(choice{harness: "codex", model: "p/m", virtualKey: "sk-bf-vk", exit: tui.ExitLogout})}

			f.run()

			f.wantCalls(checked, "chooser", "chooser")
			if f.state().Selections["default"] != (config.Selection{Harness: "codex"}) || f.keyringKey() != "sk-bf-vk" {
				t.Errorf("preferences = %+v", f.state())
			}
			got := f.configs[1]
			if !strings.HasPrefix(got.Message, test.message) || got.AfterSession || got.AgentSignedIn || len(f.store) != 0 {
				t.Errorf("chooser = %+v, store = %v", got, f.store)
			}
			// Discovery is asked once per gateway URL, however often the chooser opens.
			status := 0
			for _, request := range f.requests {
				if strings.Contains(request, "/api/agent/auth/status") {
					status++
				}
			}
			if status != 1 {
				t.Errorf("status requests = %d: %v", status, f.requests)
			}
		})
	}
}

func TestRunLaunchesWithEnterpriseSession(t *testing.T) {
	f := newRunFixture(t, Options{})
	signedIn(t, f)
	f.choosers = []chooserStep{pick(choice{harness: "claude"})}

	f.run()

	if got := f.configs[0]; !got.AgentSignedIn || got.AgentIdentity != "dev@example.com" {
		t.Errorf("chooser = %+v", got)
	}
	spec := f.specs[0]
	if spec.AgentToken != "ck-bf-agent-old" || !spec.MCP {
		t.Errorf("launch spec = %+v", spec)
	}
	f.wantCalls(checked,
		"chooser", `attachMCP claude https://gw.example "" `, "run claude",
		"chooser")
}

type failingGetSessionStore struct {
	testSessionStore
	kind secrets.Kind
}

func (store failingGetSessionStore) Get(profileID string, kind secrets.Kind) (string, error) {
	if kind == store.kind {
		return "", errors.New("keyring read failed")
	}
	return store.testSessionStore.Get(profileID, kind)
}

func TestRunWarnsWhenSessionCannotBeRead(t *testing.T) {
	const session, identity = "warning: load agent-token for context \"default\": keyring read failed\n", "warning: load Enterprise SSO identity: keyring read failed\n"
	for _, test := range []struct {
		kind   secrets.Kind
		stderr string
		token  string
	}{
		// Read once for the chooser, once for the launch, once more for the next chooser.
		{kind: secrets.AgentToken, stderr: session + session + session},
		{kind: secrets.AgentUser, stderr: identity + identity, token: "ck-bf-agent-old"},
	} {
		f := newRunFixture(t, Options{})
		signedIn(t, f)
		f.app.sessionStore = failingGetSessionStore{testSessionStore: f.store, kind: test.kind}
		f.choosers = []chooserStep{pick(choice{harness: "codex"})}

		f.run()

		if f.errOut.String() != test.stderr {
			t.Errorf("%s: stderr = %q, want %q", test.kind, f.errOut.String(), test.stderr)
		}
		if got := f.specs[0].AgentToken; got != test.token {
			t.Errorf("%s: token = %q", test.kind, got)
		}
		if got := f.configs[0]; got.AgentIdentity != "" {
			t.Errorf("%s: identity = %q", test.kind, got.AgentIdentity)
		}
	}
}

// A saved selection starts from the Ready screen, so Start checks the binary.
func TestRunDoesNotStartAnAgentThatIsNotInstalled(t *testing.T) {
	f := newRunFixture(t, Options{Worktree: "w"})
	f.uninstallAll()
	f.writeConfig(`{"base_url":"https://gw.example"}`)
	f.app.confirmInstall = func(string, string) (bool, error) { return false, nil }
	flow := &worktreeFlow{}
	f.withWorktreeFlow(flow)
	f.choosers = []chooserStep{pick(choice{harness: "codex"})}

	f.run()

	if len(f.specs) != 0 || len(flow.created) != 0 {
		t.Errorf("sessions = %d, worktrees = %v, want neither", len(f.specs), flow.created)
	}
	if got := f.configs[len(f.configs)-1].Message; got != "Codex CLI installation skipped" {
		t.Errorf("message = %q", got)
	}
}

func TestSignInPrintsURLWithoutUserInfo(t *testing.T) {
	f := newRunFixture(t, Options{})
	f.idpConfigured = true
	opened := ""
	f.app.openBrowser = func(target string) error {
		opened = target
		return f.browse(target)
	}

	if _, err := f.app.loginEnterpriseSSO(context.Background(), "default", "https://canary:canary@gw.example"); err != nil {
		t.Fatal(err)
	}

	if got := f.errOut.String(); strings.Contains(got, "canary") || !strings.Contains(got, "https://gw.example/api/agent/auth/authorize") {
		t.Errorf("stderr = %q", got)
	}
	if !strings.HasPrefix(opened, "https://canary:canary@gw.example/") {
		t.Errorf("opened %q, want the URL as configured", opened)
	}
}
