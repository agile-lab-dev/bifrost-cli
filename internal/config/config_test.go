package config

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestResolveProfileMatchesIDAndName(t *testing.T) {
	state := &State{Profiles: []Profile{{ID: "engineering", Name: "Engineering"}}}
	if got := state.ResolveProfile("engineering"); got == nil || got.ID != "engineering" {
		t.Fatalf("ResolveProfile(id) = %#v", got)
	}
	if got := state.ResolveProfile("ENGINEERING"); got == nil || got.Name != "Engineering" {
		t.Fatalf("ResolveProfile(name) = %#v", got)
	}
	if got := state.ResolveProfile("missing"); got != nil {
		t.Fatalf("ResolveProfile(missing) = %#v", got)
	}
}

func TestDeleteProfileRemovesSelectionAndAdvancesCurrent(t *testing.T) {
	state := &State{
		Profiles:      []Profile{{ID: "one", Name: "One"}, {ID: "two", Name: "Two"}},
		LastProfileID: "one",
		Selections:    map[string]Selection{"one": {Harness: "claude"}, "two": {Harness: "codex"}},
	}
	if !state.DeleteProfile("one") {
		t.Fatal("DeleteProfile() = false")
	}
	if len(state.Profiles) != 1 || state.Profiles[0].ID != "two" || state.LastProfileID != "two" {
		t.Fatalf("state after delete = %#v", state)
	}
	if _, exists := state.Selections["one"]; exists {
		t.Fatalf("deleted profile selection remains: %#v", state.Selections)
	}
	if state.DeleteProfile("missing") {
		t.Fatal("DeleteProfile(missing) = true")
	}
}

func TestSaveCreatesOwnerOnlyDirectories(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no permission bits")
	}
	for name, save := range map[string]func(path string) error{
		"state":  func(path string) error { return SaveState(path, &State{}) },
		"config": func(path string) error { return SaveConfig(path, &FileConfig{}) },
	} {
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), ".bifrost")
			if err := save(filepath.Join(dir, name+".json")); err != nil {
				t.Fatal(err)
			}
			info, err := os.Stat(dir)
			if err != nil {
				t.Fatal(err)
			}
			if info.Mode().Perm() != 0o700 {
				t.Fatalf("directory mode = %o, want 700", info.Mode().Perm())
			}
		})
	}
}
