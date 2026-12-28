package app

import (
	"context"
	"errors"
	"io"
	"os"
	"slices"
	"testing"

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
				f.choosers = []chooserStep{pick(choice{exit: tui.ExitUpdate})}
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
					return tui.ChooserResult{Exit: tui.ExitUpdate}, nil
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
