package app

import (
	"io"
	"path/filepath"
	"testing"

	"github.com/maximhq/bifrost/cli/internal/config"
	"github.com/maximhq/bifrost/cli/internal/ui/tui"
)

func TestPersistChooserPreferencesKeepsClaudeModelsSetMeanwhile(t *testing.T) {
	a := &App{errOut: io.Discard, statePath: filepath.Join(t.TempDir(), "state.json")}
	a.state = &config.State{Profiles: []config.Profile{{ID: "default"}}, Selections: map[string]config.Selection{}}
	if err := config.SaveState(a.statePath, &config.State{Profiles: []config.Profile{{ID: "default", ClaudeModels: map[string]string{"opus": "p/o"}}}}); err != nil {
		t.Fatal(err)
	}
	if err := a.persistChooserPreferences(currentContext, &a.state.Profiles[0], config.Selection{Harness: "claude"}, tui.Edits{}); err != nil {
		t.Fatal(err)
	}
	saved, err := config.LoadState(a.statePath)
	if err != nil || saved.Profiles[0].ClaudeModels["opus"] != "p/o" || a.state.Profiles[0].ClaudeModels["opus"] != "p/o" {
		t.Fatalf("saved = %+v, %v", saved, err)
	}
}
