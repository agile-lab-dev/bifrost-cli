package app

import (
	"errors"
	"strings"
	"testing"

	"github.com/maximhq/bifrost/cli/internal/config"
	"github.com/maximhq/bifrost/cli/internal/secrets"
	"github.com/maximhq/bifrost/cli/internal/ui/tui"
	"github.com/zalando/go-keyring"
)

// Only an edit writes the virtual key: one stored by another command survives.
func TestRunKeepsVirtualKeyStoredMeanwhile(t *testing.T) {
	f := newRunFixture(t, Options{})
	f.writeConfig(`{"base_url":"https://gw.example"}`)
	f.choosers = []chooserStep{func(cfg tui.ChooserConfig) (tui.ChooserResult, error) {
		if err := secrets.SetVirtualKey("default", "sk-new"); err != nil {
			t.Fatal(err)
		}
		return pick(choice{harness: "codex"})(cfg)
	}}

	f.run()

	if got := f.keyringKey(); got != "sk-new" {
		t.Errorf("keyring virtual key = %q", got)
	}
	if got := f.configs[1].Saved.VirtualKey; got != "sk-new" {
		t.Errorf("next chooser virtual key = %q", got)
	}
}

// A keyring that cannot be read holds a key as far as anyone knows.
func TestRunKeepsVirtualKeyThatCouldNotBeRead(t *testing.T) {
	f := newRunFixture(t, Options{})
	f.writeConfig(`{"base_url":"https://gw.example"}`)
	keyring.MockInitWithError(errors.New("keyring locked"))
	f.choosers = []chooserStep{func(cfg tui.ChooserConfig) (tui.ChooserResult, error) {
		keyring.MockInit() // unlocked while the chooser is open
		if err := secrets.SetVirtualKey("default", "sk-stored"); err != nil {
			t.Fatal(err)
		}
		return pick(choice{harness: "codex"})(cfg)
	}}

	f.run()

	if got := f.keyringKey(); got != "sk-stored" {
		t.Errorf("keyring virtual key = %q", got)
	}
}

func TestRunClearsVirtualKeyOnEdit(t *testing.T) {
	f := newRunFixture(t, Options{})
	f.writeConfig(`{"base_url":"https://gw.example"}`)
	if err := secrets.SetVirtualKey("default", "sk-old"); err != nil {
		t.Fatal(err)
	}
	f.choosers = []chooserStep{func(tui.ChooserConfig) (tui.ChooserResult, error) {
		return tui.ChooserResult{Exit: tui.ExitSave, Edits: tui.Edits{VirtualKey: new("")}}, nil
	}}

	f.run()

	if got := f.keyringKey(); got != "" {
		t.Errorf("keyring virtual key = %q", got)
	}
}

func TestRunQuitAndSave(t *testing.T) {
	f := newRunFixture(t, Options{})
	f.choosers = []chooserStep{pick(choice{exit: tui.ExitSave, harness: "codex", model: "p/m", virtualKey: "sk-bf-vk"})}

	f.run()

	f.wantCalls(checked, "chooser")
	state := f.state()
	if state.Selections["default"] != (config.Selection{Harness: "codex"}) || state.ProfileByID("default").BaseURL != testGateway {
		t.Errorf("state = %+v", state)
	}
	if got := f.keyringKey(); got != "sk-bf-vk" {
		t.Errorf("keyring virtual key = %q", got)
	}
}

func TestRunSavesBeforeUpdate(t *testing.T) {
	f := newRunFixture(t, Options{})
	f.choosers = []chooserStep{pick(choice{exit: tui.ExitUpdate, harness: "codex", model: "p/m"})}
	f.expectReexec(nil)

	f.run()

	if got := f.state().Selections["default"]; got != (config.Selection{Harness: "codex"}) {
		t.Errorf("selection = %+v", got)
	}
}

// No exit acts on edits that are not stored: the chooser opens with them again.
func TestRunReopensWhenEditsCannotBeSaved(t *testing.T) {
	for name, exit := range map[string]tui.Exit{
		"launch": tui.ExitLaunch, "install": tui.ExitInstall, "sign in": tui.ExitLogin,
		"sign out": tui.ExitLogout, "update": tui.ExitUpdate, "quit": tui.ExitSave,
	} {
		t.Run(name+"/keyring", func(t *testing.T) {
			f := newRunFixture(t, Options{})
			f.writeConfig(`{"base_url":"https://gw.example"}`)
			keyring.MockInitWithError(errors.New("keyring locked"))
			t.Cleanup(keyring.MockInit)
			f.choosers = []chooserStep{pick(choice{exit: exit, harness: "codex", virtualKey: "sk-bf-vk"})}

			f.run()

			f.wantCalls(checked, "chooser", "chooser")
			got := f.configs[1]
			if !strings.HasPrefix(got.Message, "Changes not saved: ") || !strings.Contains(got.Message, "keyring locked") {
				t.Errorf("message = %q", got.Message)
			}
			if got.Edits.VirtualKey == nil || *got.Edits.VirtualKey != "sk-bf-vk" || got.Edits.Harness == nil || got.Saved.VirtualKey != "" || got.Saved.Harness != "" {
				t.Errorf("chooser = %+v", got)
			}
		})
		t.Run(name+"/state", func(t *testing.T) {
			f := newRunFixture(t, Options{})
			f.writeConfig(`{"base_url":"https://gw.example"}`)
			f.choosers = []chooserStep{func(cfg tui.ChooserConfig) (tui.ChooserResult, error) {
				f.blockState()
				return pick(choice{exit: exit, baseURL: "https://new.example", harness: "codex", claudeModels: map[string]string{"opus": "p/o"}})(cfg)
			}}

			f.run()

			f.wantCalls(checked, "chooser", "chooser")
			got := f.configs[1]
			if got.Saved.BaseURL != testGateway || got.Saved.Harness != "" || len(got.Saved.ClaudeModels) != 0 || len(got.Edits.Unsaved()) != 3 {
				t.Errorf("chooser = %+v", got)
			}
		})
	}
}

// Without edits nothing is written, so a state file that cannot be written does not matter.
func TestRunLaunchesUneditedWithoutSaving(t *testing.T) {
	f := newRunFixture(t, Options{})
	f.writeConfig(`{"base_url":"https://gw.example","default_harness":"codex","default_model":"p/m"}`)
	f.choosers = []chooserStep{func(cfg tui.ChooserConfig) (tui.ChooserResult, error) {
		f.blockState()
		return pick(choice{})(cfg)
	}}

	f.run()

	f.wantCalls(checked, "chooser", `attachMCP codex https://gw.example "" `, "run codex", "chooser")
	if f.errOut.Len() != 0 {
		t.Errorf("stderr = %q", f.errOut.String())
	}
}

// The agent's nested commands name the context, so a launch without edits stores a new one.
func TestRunStoresANewContextWithoutEdits(t *testing.T) {
	f := newRunFixture(t, Options{})
	f.writeConfig(`{"base_url":"https://gw.example","default_harness":"codex"}`)
	f.choosers = []chooserStep{pick(choice{})}

	f.run()

	if f.state().ProfileByID("default") == nil {
		t.Errorf("state = %+v", f.state())
	}
}
