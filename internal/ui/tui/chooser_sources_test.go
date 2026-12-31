package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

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
