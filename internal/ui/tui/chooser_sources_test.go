package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// AC-7: without a context the rows that store something are absent, keys included.
func TestSummaryWithoutAContextOffersNoSaving(t *testing.T) {
	m := newChooserModel(ChooserConfig{
		Saved:        Selection{BaseURL: "https://gw.example", Harness: "codex", Model: "p/m"},
		Harnesses:    []HarnessOption{{ID: "codex", Label: "Codex", SupportsModelOverride: true}},
		SavesNothing: true, AgentSignedIn: true,
	})
	view := ansi.Strip(m.View())
	for _, absent := range []string{"Quit & Save", "Virtual key", "Enterprise SSO"} {
		if strings.Contains(view, absent) {
			t.Errorf("view offers %q:\n%s", absent, view)
		}
	}
	if !strings.Contains(view, "nothing is saved") {
		t.Errorf("view has no note:\n%s", view)
	}
	for _, key := range []string{"x", "v", "a"} {
		next, _ := m.updateSummaryShortcut(key)
		if next.exit != ExitDiscard || next.editing != fieldNone || next.prompt != promptNone {
			t.Errorf("key %q did something", key)
		}
	}
}

func TestSummaryNamesTheSourceUntilTheValueIsEdited(t *testing.T) {
	m := newChooserModel(ChooserConfig{
		Saved:     Selection{BaseURL: "https://gw.example", Harness: "codex", Model: "p/m"},
		Harnesses: []HarnessOption{{ID: "codex", Label: "Codex", SupportsModelOverride: true}},
		Sources:   Sources{Model: "BIFROST_MODEL"},
	})
	if view := ansi.Strip(m.View()); !strings.Contains(view, "p/m  from BIFROST_MODEL") {
		t.Errorf("view:\n%s", view)
	}
	m.chosen.Model = "p/new"
	if view := ansi.Strip(m.View()); strings.Contains(view, "from BIFROST_MODEL") {
		t.Errorf("view:\n%s", view)
	}
}
