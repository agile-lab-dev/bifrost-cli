package tui

import (
	"context"
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/maximhq/bifrost/cli/internal/config"
)

// press sends keys to the chooser, running model fetches as they are issued.
func press(m chooserModel, keys ...string) chooserModel {
	special := map[string]tea.KeyType{"enter": tea.KeyEnter, "esc": tea.KeyEsc, "up": tea.KeyUp, "down": tea.KeyDown, "delete": tea.KeyDelete, "backspace": tea.KeyBackspace}
	for _, key := range keys {
		msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)}
		if kind, ok := special[key]; ok {
			msg = tea.KeyMsg{Type: kind}
		}
		next, cmd := m.Update(msg)
		m = next.(chooserModel)
		if m.phase == phaseModel && m.loading && cmd != nil {
			next, _ = m.Update(cmd())
			m = next.(chooserModel)
		}
	}
	return m
}

func claudeChooser(id, model string, roles map[string]string) chooserModel {
	return newChooserModel(ChooserConfig{
		Saved: Selection{BaseURL: "http://localhost:8080", Harness: id, Model: model, ClaudeModels: roles},

		Harnesses: []HarnessOption{{ID: id, Label: id, Installed: true, SupportsModelOverride: true}},

		FetchModels: func(context.Context, string, string, config.Project) ([]string, error) {
			return []string{"p/a", "p/b"}, nil
		},
	})
}

func TestChooserClaudeModelsOnlyForClaude(t *testing.T) {
	m := claudeChooser("claude", "p/main", nil)
	if view := m.View(); !strings.Contains(view, "c  Claude models   none set") {
		t.Fatalf("view = %q", view)
	}
	if got := press(m, "c"); got.phase != phaseClaudeModels || !strings.Contains(got.View(), "p/main (main model)") || !strings.Contains(got.View(), "(not set)") {
		t.Fatalf("phase = %v, view = %q", got.phase, got.View())
	}
	m.summaryIdx = m.summaryIndexForAction(summaryActionClaudeModels)
	if got := press(m, "enter"); got.phase != phaseClaudeModels {
		t.Fatalf("phase = %v", got.phase)
	}
	other := claudeChooser("codex", "p/main", nil)
	if view := other.View(); strings.Contains(view, "Claude models") || press(other, "c").phase != phaseSummary {
		t.Fatalf("view = %q", view)
	}
}

func TestChooserClaudeModelsSetAndClearKeepMainModel(t *testing.T) {
	m := press(claudeChooser("claude", "p/main", nil), "c", "down", "enter", "enter")
	if m.phase != phaseClaudeModels || m.chosen.ClaudeModels["sonnet"] != "p/a" || m.chosen.Model != "p/main" {
		t.Fatalf("phase = %v, roles = %v, main = %q", m.phase, m.chosen.ClaudeModels, m.chosen.Model)
	}
	for _, key := range []string{"x", "delete", "backspace"} {
		got := press(m, key)
		if len(got.chosen.ClaudeModels) != 0 || got.chosen.Model != "p/main" {
			t.Fatalf("%s: roles = %v, main = %q", key, got.chosen.ClaudeModels, got.chosen.Model)
		}
	}
	if got := press(m, "esc"); got.phase != phaseSummary || !strings.Contains(got.View(), "1 set") {
		t.Fatalf("view = %q", got.View())
	}
}

func TestChooserPickerEscKeepsMainModel(t *testing.T) {
	for _, keys := range [][]string{
		{"m", "esc"},
		{"m", "down", "esc"},
		{"m", "b", "esc", "esc"},
		{"c", "enter", "down", "esc", "esc"},
		{"c", "enter", "b", "esc", "esc", "esc"},
	} {
		m := press(claudeChooser("claude", "p/main", nil), keys...)
		if m.phase != phaseSummary || m.chosen.Model != "p/main" || len(m.chosen.ClaudeModels) != 0 {
			t.Errorf("%v: phase = %v, main = %q, roles = %v", keys, m.phase, m.chosen.Model, m.chosen.ClaudeModels)
		}
	}
}

func TestChooserIgnoresLateModelFetch(t *testing.T) {
	m := claudeChooser("claude", "p/main", nil)
	next, fetch := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("m")})
	m = press(next.(chooserModel), "esc")
	next, _ = m.Update(fetch())
	if got := next.(chooserModel); got.phase != phaseSummary || got.chosen.Model != "p/main" {
		t.Fatalf("phase = %v, main = %q", got.phase, got.chosen.Model)
	}
}

func TestChooserShowsErrorsInPopups(t *testing.T) {
	m := claudeChooser("claude", "p/main", nil)
	m.commands = newCommands(ChooserConfig{FetchModels: func(context.Context, string, string, config.Project) ([]string, error) {
		return nil, errors.New("gateway down")
	}})
	m = press(m, "c", "enter")
	if view := m.View(); !strings.Contains(view, "Model: opus") || !strings.Contains(view, "gateway down") {
		t.Fatalf("view = %q", view)
	}
}

func TestChooserOpusplanBlocksStart(t *testing.T) {
	m := claudeChooser("claude", "opusplan", nil)
	m.summaryIdx = m.summaryIndexForAction(summaryActionLaunch)
	got := press(m, "enter")
	if got.exit == ExitLaunch || got.phase != phaseClaudeModels || !strings.Contains(got.roleErr, "requires real opus and sonnet") {
		t.Fatalf("exit = %v, phase = %v, err = %q", got.exit, got.phase, got.roleErr)
	}
	m.chosen.ClaudeModels = map[string]string{"opus": "p/o", "sonnet": "p/s"}
	if got := press(m, "enter"); got.exit != ExitLaunch {
		t.Fatal("expected Start with real opus and sonnet")
	}
}

func TestChooserIgnoresCancelledPickerFetch(t *testing.T) {
	update := func(m chooserModel, msg tea.Msg) (chooserModel, tea.Cmd) {
		next, cmd := m.Update(msg)
		return next.(chooserModel), cmd
	}
	m := press(claudeChooser("claude", "p/main", nil), "c")
	m, stale := update(m, tea.KeyMsg{Type: tea.KeyEnter})
	m = press(m, "esc", "j")
	m, fresh := update(m, tea.KeyMsg{Type: tea.KeyEnter})
	if m, _ = update(m, stale()); !m.loading {
		t.Fatal("cancelled picker's fetch was accepted")
	}
	m, _ = update(m, fresh())
	m = press(m, "b")
	if m, _ = update(m, stale()); m.filterInput.Value() != "b" || m.highlightedModel() != "p/b" {
		t.Fatalf("filter = %q, model = %q", m.filterInput.Value(), m.highlightedModel())
	}
}
