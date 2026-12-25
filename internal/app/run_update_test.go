package app

import (
	"context"
	"errors"
	"io"
	"os"
	"slices"
	"strings"
	"testing"

	cliruntime "github.com/maximhq/bifrost/cli/internal/runtime"
	"github.com/maximhq/bifrost/cli/internal/ui/tui"
	"github.com/maximhq/bifrost/cli/internal/update"
)

// expectReexec makes the re-exec return done and checks what it restarts.
func (f *runFixture) expectReexec(done error) {
	f.app.reexec = func(path string, args, env []string) error {
		f.call("reexec")
		executable, err := os.Executable()
		if err != nil {
			f.t.Fatal(err)
		}
		if path != executable || !slices.Equal(args, os.Args) || !slices.Equal(env, os.Environ()) {
			f.t.Errorf("reexec(%q, %v, %d variables)", path, args, len(env))
		}
		return done
	}
}

func available() *update.CheckResult {
	return &update.CheckResult{LatestVersion: "v2.0.0", UpdateAvailable: true, CheckedAt: 1234}
}

// answerUpdate answers the startup update prompt.
func (f *runFixture) answerUpdate(yes bool, err error) {
	f.app.confirmUpdate = func(header, version string, in io.Reader, out io.Writer) (bool, error) {
		f.call("confirmUpdate %s", version)
		if header == "" || header != f.app.bootHeader || in != f.app.in {
			f.t.Errorf("confirmUpdate(header %q, in %v)", header, in)
		}
		f.writers(out, &f.errOut)
		return yes, err
	}
}

func TestRunDeclinedUpdateOpensChooser(t *testing.T) {
	f := newRunFixture(t, Options{})
	f.updateResult = available()
	f.answerUpdate(false, nil)

	f.run()

	f.wantCalls(checked, "confirmUpdate v2.0.0", "chooser")
	if got := f.configs[0].UpdateVersion; got != "" {
		t.Errorf("chooser update version = %q, want it dropped once declined", got)
	}
	if state := f.state(); state.LastKnownVersion != "v2.0.0" || state.LastVersionCheck != 1234 {
		t.Errorf("state = %+v", state)
	}
}

func TestRunSkipsPromptWithoutUpdate(t *testing.T) {
	t.Run("not checked", func(t *testing.T) {
		f := newRunFixture(t, Options{})
		f.run()
		f.wantCalls(checked, "chooser")
		f.nothingPersisted()
	})
	t.Run("up to date", func(t *testing.T) {
		f := newRunFixture(t, Options{})
		f.updateResult = &update.CheckResult{LatestVersion: "v1.0.0", CheckedAt: 1234}
		f.run()
		f.wantCalls(checked, "chooser")
		if state := f.state(); state.LastKnownVersion != "v1.0.0" || state.LastVersionCheck != 1234 {
			t.Errorf("state = %+v", state)
		}
	})
}

// A cached version can be newer than the latest release, such as a deleted one.
func TestRunUpdateWithNothingToInstallOpensChooser(t *testing.T) {
	for name, fromChooser := range map[string]bool{"at startup": false, "from chooser": true} {
		t.Run(name, func(t *testing.T) {
			f := newRunFixture(t, Options{})
			want := []string{checked, "confirmUpdate v2.0.0", "selfUpdate v1.0.0", "chooser"}
			if fromChooser {
				f.choosers = []chooserStep{pick(tui.ChooserResult{UpdateRequested: true})}
				want = []string{checked, "chooser", "selfUpdate v1.0.0", "chooser"}
			} else {
				f.updateResult = available()
				f.answerUpdate(true, nil)
			}
			f.app.selfUpdate = func(_ io.Writer, version string) (bool, error) {
				f.call("selfUpdate %s", version)
				return false, nil
			}

			f.run()

			f.wantCalls(want...)
			if state := f.state(); state.LastKnownVersion != "" || state.LastVersionCheck != 0 {
				t.Errorf("state = %+v, want the cached version dropped", state)
			}
		})
	}
}

func TestRunAcceptedUpdateRestarts(t *testing.T) {
	f := newRunFixture(t, Options{})
	f.updateResult = available()
	f.answerUpdate(true, nil)
	restarted := errors.New("restarted")
	f.expectReexec(restarted)

	if err := f.app.Run(context.Background()); !errors.Is(err, restarted) {
		t.Fatalf("Run() = %v", err)
	}
	f.wantCalls(checked, "confirmUpdate v2.0.0", "selfUpdate v1.0.0", "reexec")
}

func TestRunReturnsUpdateErrors(t *testing.T) {
	broken := errors.New("boom")
	t.Run("prompt", func(t *testing.T) {
		f := newRunFixture(t, Options{})
		f.updateResult = available()
		f.answerUpdate(false, broken)
		if err := f.app.Run(context.Background()); !errors.Is(err, broken) {
			t.Fatalf("Run() = %v", err)
		}
		f.wantCalls(checked, "confirmUpdate v2.0.0")
	})
	for name, requested := range map[string]bool{"install at startup": false, "install from chooser": true} {
		t.Run(name, func(t *testing.T) {
			f := newRunFixture(t, Options{})
			want := []string{checked}
			if requested {
				f.choosers = []chooserStep{func(tui.ChooserConfig) (tui.ChooserResult, error) {
					return tui.ChooserResult{UpdateRequested: true}, nil
				}}
				want = append(want, "chooser")
			} else {
				f.updateResult = available()
				f.answerUpdate(true, nil)
				want = append(want, "confirmUpdate v2.0.0")
			}
			f.app.selfUpdate = func(io.Writer, string) (bool, error) { return false, broken }
			err := f.app.Run(context.Background())
			if !errors.Is(err, broken) || err.Error() != "update failed: boom" {
				t.Fatalf("Run() = %v", err)
			}
			f.wantCalls(want...)
		})
	}
}

func TestRunUpdateRequestedFromChooserRestarts(t *testing.T) {
	f := newRunFixture(t, Options{})
	f.choosers = []chooserStep{func(tui.ChooserConfig) (tui.ChooserResult, error) {
		return tui.ChooserResult{UpdateRequested: true}, nil
	}}
	f.expectReexec(nil)

	f.run()

	f.wantCalls(checked, "chooser", "selfUpdate v1.0.0", "reexec")
}

type tabRun func(cliruntime.NewTabFunc) error

// tabs answers the tabbed runs in order.
func (f *runFixture) tabs(runs ...tabRun) {
	f.app.runTabbed = func(_ context.Context, out, errOut io.Writer, version, updateVersion string, newTab cliruntime.NewTabFunc) error {
		f.writers(out, errOut)
		f.call("runTabbed %s %q", version, updateVersion)
		if len(runs) == 0 {
			return cliruntime.ErrQuit
		}
		run := runs[0]
		runs = runs[1:]
		return run(newTab)
	}
}

func TestRunTabbedReturnsToTabsUntilQuit(t *testing.T) {
	f := newRunFixture(t, Options{Tabs: true})
	f.updateResult = available()
	f.answerUpdate(false, nil)
	open := func(newTab cliruntime.NewTabFunc) error {
		_, err := newTab(context.Background(), nil, nil, nil, nil)
		return err
	}
	f.tabs(open, open, open)

	f.run()

	// A nil result runs the tabs again; the chooser then quits each time.
	f.wantCalls(checked, "confirmUpdate v2.0.0",
		`runTabbed v1.0.0 ""`, "chooser", `runTabbed v1.0.0 ""`, "chooser",
		`runTabbed v1.0.0 ""`, "chooser", `runTabbed v1.0.0 ""`)
	for index, got := range f.configs {
		if got.AfterSession != (index > 0) || got.Message != "" {
			t.Errorf("chooser %d: after session = %t, message = %q", index, got.AfterSession, got.Message)
		}
	}
}

func TestRunTabbedResults(t *testing.T) {
	broken, restarted := errors.New("tabs broke"), errors.New("restarted")
	for name, test := range map[string]struct {
		result error
		want   error
		calls  []string
	}{
		"failure": {result: broken, want: broken},
		"update":  {result: cliruntime.ErrUpdateRequested, want: restarted, calls: []string{"selfUpdate v1.0.0", "reexec"}},
	} {
		t.Run(name, func(t *testing.T) {
			f := newRunFixture(t, Options{Tabs: true})
			f.expectReexec(restarted)
			f.tabs(func(cliruntime.NewTabFunc) error { return test.result })
			if err := f.app.Run(context.Background()); !errors.Is(err, test.want) {
				t.Fatalf("Run() = %v, want %v", err, test.want)
			}
			f.wantCalls(append([]string{checked, `runTabbed v1.0.0 ""`}, test.calls...)...)
		})
	}
}

// chooserValues are the choices a chooser opens with.
func chooserValues(c tui.ChooserConfig) []string {
	return []string{c.BaseURL, c.VirtualKey, c.Harness, c.Model, c.Worktree}
}

// A seed fills the chooser it opens, each time, and is not remembered.
func TestRunTabbedSeedAppliesToItsChooserOnly(t *testing.T) {
	f := newRunFixture(t, Options{Tabs: true, Worktree: "wt"})
	f.writeConfig(`{"base_url":"https://gw.example","virtual_key":"sk-bf-vk","default_harness":"codex","default_model":"p/m"}`)
	seed := &cliruntime.LaunchSpec{
		BaseURL: "https://seed.example", VirtualKey: "sk-bf-seed", Model: "p/seed", Worktree: "seed",
	}
	seed.Harness.ID = "pi"
	f.tabs(func(newTab cliruntime.NewTabFunc) error {
		for _, from := range []*cliruntime.LaunchSpec{seed, seed, nil} {
			if spec, err := newTab(context.Background(), nil, nil, nil, from); spec != nil || err != nil {
				t.Errorf("newTab() = %v, %v", spec, err)
			}
		}
		return cliruntime.ErrQuit
	})

	f.run()

	seeded := []string{"https://seed.example", "sk-bf-seed", "pi", "p/seed", "seed"}
	remembered := []string{testGateway, "sk-bf-vk", "codex", "p/m", "wt"}
	for index, want := range [][]string{seeded, seeded, remembered} {
		if got := chooserValues(f.configs[index]); !slices.Equal(got, want) {
			t.Errorf("chooser %d = %q, want %q", index, got, want)
		}
	}
}

// A tab's chooser starts from the tab being edited, then from the user's edits.
func TestRunTabbedChooser(t *testing.T) {
	f := newRunFixture(t, Options{Tabs: true})
	signedIn(t, f)
	f.choosers = []chooserStep{
		pick(tui.ChooserResult{Harness: "nope", Model: "p/edited", VirtualKey: "sk-bf-edited", Worktree: "edited"}),
		func(cfg tui.ChooserConfig) (tui.ChooserResult, error) {
			cfg.Notify("careful", true)
			cfg.Notify("done", false)
			return pick(tui.ChooserResult{Harness: "codex", Model: "p/edited"})(cfg)
		},
	}
	seed := &cliruntime.LaunchSpec{
		BaseURL: "https://seed.example", VirtualKey: "sk-bf-seed", Model: "p/seed", Worktree: "seed",
	}
	seed.Harness.ID = "pi"
	input := strings.NewReader("")
	var notices []string
	var spec *cliruntime.LaunchSpec
	f.tabs(func(newTab cliruntime.NewTabFunc) error {
		var err error
		spec, err = newTab(context.Background(),
			func(level cliruntime.TabNoticeLevel, message string) {
				kind := "info"
				if level == cliruntime.TabNoticeError {
					kind = "error"
				}
				notices = append(notices, kind+": "+message)
			},
			func() string { return "tab bar" }, input, seed)
		if err != nil {
			t.Errorf("newTab() = %v", err)
		}
		return cliruntime.ErrQuit
	})

	f.run()

	f.wantCalls(checked, `runTabbed v1.0.0 ""`, "chooser", "chooser", `attachMCP codex https://gw.example ""`)
	for _, got := range f.configs {
		if got.ReservedRows != 1 || got.Input != io.Reader(input) || got.TabBarLine == nil || got.TabBarLine() != "tab bar" {
			t.Errorf("chooser lost the tab bar or input: %+v", got)
		}
	}
	first, second := f.configs[0], f.configs[1]
	if want := []string{"https://seed.example", "sk-bf-seed", "pi", "p/seed", "seed"}; !slices.Equal(chooserValues(first), want) {
		t.Errorf("seeded chooser = %v", chooserValues(first))
	}
	if !slices.Contains(f.requests, "GET https://seed.example/api/agent/auth/status ") {
		t.Errorf("SSO not discovered on the seeded URL: %q", f.requests)
	}
	// The session belongs to the profile's gateway, not to the seeded one.
	if first.AgentSignedIn || !second.AgentSignedIn {
		t.Errorf("signed in = %t, %t", first.AgentSignedIn, second.AgentSignedIn)
	}
	if want := []string{testGateway, "sk-bf-edited", "nope", "p/edited", "edited"}; !slices.Equal(chooserValues(second), want) {
		t.Errorf("second chooser = %v, want the seed applied only once", chooserValues(second))
	}
	if want := []string{"error: careful", "info: done"}; !slices.Equal(notices, want) {
		t.Errorf("notices = %v", notices)
	}
	if spec == nil || spec.Harness.ID != "codex" || spec.Model != "p/edited" || spec.AgentToken != "ck-bf-agent-old" {
		t.Errorf("launch spec = %+v", spec)
	}
	if len(f.specs) != 0 {
		t.Error("tabbed mode launched natively")
	}
}

func TestRunTabbedChooserDismissals(t *testing.T) {
	for name, test := range map[string]struct {
		result tui.ChooserResult
		want   error
	}{
		"back to tabs": {result: tui.ChooserResult{BackToTabs: true}, want: cliruntime.ErrBackToTabs},
		"update":       {result: tui.ChooserResult{UpdateRequested: true}, want: cliruntime.ErrUpdateRequested},
		"quit":         {result: tui.ChooserResult{Quit: true}},
	} {
		t.Run(name, func(t *testing.T) {
			f := newRunFixture(t, Options{Tabs: true})
			signedIn(t, f)
			f.choosers = []chooserStep{func(tui.ChooserConfig) (tui.ChooserResult, error) { return test.result, nil }}
			f.tabs(func(newTab cliruntime.NewTabFunc) error {
				spec, err := newTab(context.Background(), nil, nil, nil, nil)
				if spec != nil || !errors.Is(err, test.want) {
					t.Errorf("newTab() = %v, %v, want %v", spec, err, test.want)
				}
				return cliruntime.ErrQuit
			})
			f.run()
			// Their empty base URL is not an edit that ends the session.
			if len(f.store) != 3 {
				t.Errorf("store = %v", f.store)
			}
		})
	}
}
