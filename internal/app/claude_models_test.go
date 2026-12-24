package app

import (
	"io"
	"maps"
	"path/filepath"
	"testing"

	"github.com/maximhq/bifrost/cli/internal/config"
	"github.com/zalando/go-keyring"
)

func TestPersistChooserPreferencesKeepsClaudeModelsSetMeanwhile(t *testing.T) {
	keyring.MockInit()
	a := &App{errOut: io.Discard, statePath: filepath.Join(t.TempDir(), "state.json")}
	a.state = &config.State{Profiles: []config.Profile{{ID: "default"}}, Selections: map[string]config.Selection{}}
	if err := config.SaveState(a.statePath, &config.State{Profiles: []config.Profile{{ID: "default", ClaudeModels: map[string]string{"opus": "p/o"}}}}); err != nil {
		t.Fatal(err)
	}
	a.persistChooserPreferences(&a.state.Profiles[0], config.Selection{Harness: "claude"}, "")
	saved, err := config.LoadState(a.statePath)
	if err != nil || saved.Profiles[0].ClaudeModels["opus"] != "p/o" || a.state.Profiles[0].ClaudeModels["opus"] != "p/o" {
		t.Fatalf("saved = %+v, %v", saved, err)
	}
}

func TestSaveClaudeModel(t *testing.T) {
	a := &App{statePath: filepath.Join(t.TempDir(), "state.json")}
	profile := &config.Profile{ID: "default", BaseURL: "http://localhost:8080"}
	// A missing profile is created.
	if _, err := a.saveClaudeModel(profile, "opus", "p/o"); err != nil {
		t.Fatal(err)
	}
	saved, err := config.LoadState(a.statePath)
	if err != nil || saved.ProfileByID("default").BaseURL != profile.BaseURL || saved.Profiles[0].ClaudeModels["opus"] != "p/o" {
		t.Fatalf("saved = %+v, %v", saved, err)
	}
	// Changes made on disk meanwhile survive.
	saved.Profiles[0].ClaudeModels["haiku"] = "p/h"
	saved.Profiles = append(saved.Profiles, config.Profile{ID: "other"})
	if err := config.SaveState(a.statePath, saved); err != nil {
		t.Fatal(err)
	}
	models, err := a.saveClaudeModel(profile, "opus", "")
	want := map[string]string{"haiku": "p/h"}
	if err != nil || !maps.Equal(models, want) || !maps.Equal(profile.ClaudeModels, want) {
		t.Fatalf("models = %v, profile = %v, %v", models, profile.ClaudeModels, err)
	}
	saved, err = config.LoadState(a.statePath)
	if err != nil || len(saved.Profiles) != 2 || !maps.Equal(saved.Profiles[0].ClaudeModels, want) {
		t.Fatalf("saved = %+v, %v", saved, err)
	}
}
