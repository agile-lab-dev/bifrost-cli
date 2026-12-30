package app

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/maximhq/bifrost/cli/internal/config"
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

func TestRunOffersUpdateInChooser(t *testing.T) {
	f := newRunFixture(t, Options{})
	f.updateResult = available()
	f.choosers = []chooserStep{pick(choice{harness: "claude", model: "m"})}

	f.run()

	// The offer outlives a session, and is known at once in the next chooser.
	if want := []string{"v2.0.0", "v2.0.0"}; !slices.Equal(f.updates, want) || f.configs[1].UpdateVersion != "v2.0.0" {
		t.Errorf("updates = %q, second chooser starts with %q", f.updates, f.configs[1].UpdateVersion)
	}
	if state := f.state(); state.LastKnownVersion != "v2.0.0" || state.LastVersionCheck != 1234 {
		t.Errorf("state = %+v", state)
	}
}

func TestRunWithoutUpdateOffersNone(t *testing.T) {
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
		if want := []string{""}; !slices.Equal(f.updates, want) {
			t.Errorf("updates = %q, want %q", f.updates, want)
		}
		if state := f.state(); state.LastKnownVersion != "v1.0.0" || state.LastVersionCheck != 1234 {
			t.Errorf("state = %+v", state)
		}
	})
}

// The chooser stays open for long, so another command can write state.json
// between its start and the moment the version check is saved.
func TestRunVersionCheckKeepsOtherChangesToState(t *testing.T) {
	f := newRunFixture(t, Options{})
	f.updateResult = available()
	f.choosers = []chooserStep{func(tui.ChooserConfig) (tui.ChooserResult, error) {
		f.saveState(&config.State{LastProfileID: "work", Profiles: []config.Profile{{ID: "work"}}})
		return tui.ChooserResult{Exit: tui.ExitDiscard}, nil
	}}

	f.run()

	if state := f.state(); state.LastProfileID != "work" || state.LastKnownVersion != "v2.0.0" {
		t.Errorf("state = %+v, want the other command's context and the version", state)
	}
}

// Nothing the network or an agent answers may delay the chooser.
func TestRunOpensChooserBeforeAnyCheckAnswers(t *testing.T) {
	f := newRunFixture(t, Options{})
	f.writeConfig(`{"base_url":"https://gw.example","default_harness":"codex","default_model":"p/m"}`)
	f.app.checkUpdate = func(string, string) <-chan *update.CheckResult { return nil } // never answers
	f.app.httpClient = &http.Client{Transport: testRoundTripper(func(r *http.Request) (*http.Response, error) {
		t.Errorf("%s was requested before the chooser opened", r.URL)
		return nil, errors.New("blocked")
	})}
	marker := filepath.Join(f.home, "asked")
	f.installScript("codex", "#!/bin/sh\n: > '"+marker+"'\n")
	opened := false
	f.app.runChooser = func(cfg tui.ChooserConfig) (tui.ChooserResult, error) {
		opened = true
		index := slices.IndexFunc(cfg.Harnesses, func(o tui.HarnessOption) bool { return o.ID == "codex" })
		if got := cfg.Harnesses[index]; !got.Installed || got.Version != "" {
			t.Errorf("codex = %+v, want installed with an unknown version", got)
		}
		return tui.ChooserResult{}, nil
	}

	f.run()

	if _, err := os.Stat(marker); !opened || !os.IsNotExist(err) {
		t.Errorf("opened = %t, agent asked for its version: %v", opened, err)
	}
}

func TestRunRemembersAgentVersions(t *testing.T) {
	f := newRunFixture(t, Options{})
	f.install("codex")
	f.choosers = []chooserStep{func(cfg tui.ChooserConfig) (tui.ChooserResult, error) {
		if got := cfg.DetectVersions()["codex"]; got != "stub" {
			t.Errorf("detected version = %q", got)
		}
		return tui.ChooserResult{Exit: tui.ExitUpdate}, nil
	}}
	f.app.selfUpdate = func(io.Writer, string) (bool, error) { return false, nil }

	f.run()

	index := slices.IndexFunc(f.configs[1].Harnesses, func(o tui.HarnessOption) bool { return o.ID == "codex" })
	if got := f.configs[1].Harnesses[index].Version; got != "stub" {
		t.Errorf("version in the next chooser = %q", got)
	}
}

// A cached version can be newer than the latest release, such as a deleted one.
func TestRunUpdateWithNothingToInstallReopensChooser(t *testing.T) {
	f := newRunFixture(t, Options{})
	f.updateResult = available()
	f.choosers = []chooserStep{pick(choice{exit: tui.ExitUpdate})}
	f.app.selfUpdate = func(_ io.Writer, version string) (bool, error) {
		f.call("selfUpdate %s", version)
		return false, nil
	}

	f.run()

	f.wantCalls(checked, "chooser", "selfUpdate v1.0.0", "chooser")
	if want := []string{"v2.0.0", ""}; !slices.Equal(f.updates, want) || f.configs[1].UpdateVersion != "" {
		t.Errorf("updates = %q, want the offer dropped", f.updates)
	}
	if state := f.state(); state.LastKnownVersion != "" || state.LastVersionCheck != 0 {
		t.Errorf("state = %+v, want the cached version dropped", state)
	}
}

func TestRunReturnsUpdateErrors(t *testing.T) {
	broken := errors.New("boom")
	f := newRunFixture(t, Options{})
	f.choosers = []chooserStep{pick(choice{exit: tui.ExitUpdate})}
	f.app.selfUpdate = func(io.Writer, string) (bool, error) { return false, broken }

	err := f.app.Run(context.Background())

	if !errors.Is(err, broken) || err.Error() != "update failed: boom" {
		t.Fatalf("Run() = %v", err)
	}
	f.wantCalls(checked, "chooser")
}

func TestRunUpdateRequestedFromChooserRestarts(t *testing.T) {
	f := newRunFixture(t, Options{})
	f.choosers = []chooserStep{func(tui.ChooserConfig) (tui.ChooserResult, error) {
		return tui.ChooserResult{Exit: tui.ExitUpdate}, nil
	}}
	f.expectReexec(nil)

	f.run()

	f.wantCalls(checked, "chooser", "selfUpdate v1.0.0", "reexec")
}

// A session error belongs to the chooser right after the session, not to later ones.
func TestRunDeclinedUpdateDropsSessionError(t *testing.T) {
	f := newRunFixture(t, Options{})
	f.app.selfUpdate = func(io.Writer, string) (bool, error) { return false, nil }
	f.sessions = []error{errors.New("exit status 1")}
	f.choosers = []chooserStep{
		pick(choice{harness: "claude", model: "m"}),
		pick(choice{exit: tui.ExitUpdate}),
		func(tui.ChooserConfig) (tui.ChooserResult, error) { return tui.ChooserResult{}, nil },
	}

	f.run()

	var messages []string
	for _, cfg := range f.configs {
		messages = append(messages, cfg.Message)
	}
	if want := []string{"", "exit status 1", ""}; !slices.Equal(messages, want) {
		t.Errorf("messages = %q, want %q", messages, want)
	}
}

// Leaving the chooser carries no base URL: that is not an edit that ends the session.
func TestRunChooserDismissalKeepsSSOSession(t *testing.T) {
	for name, result := range map[string]tui.ChooserResult{
		"update": {Exit: tui.ExitUpdate},
		"quit":   {Exit: tui.ExitDiscard},
	} {
		t.Run(name, func(t *testing.T) {
			f := newRunFixture(t, Options{})
			signedIn(t, f)
			f.app.selfUpdate = func(io.Writer, string) (bool, error) { return false, nil }
			f.choosers = []chooserStep{func(tui.ChooserConfig) (tui.ChooserResult, error) { return result, nil }}

			f.run()

			if len(f.store) != 3 {
				t.Errorf("store = %v", f.store)
			}
		})
	}
}
