package tui

import (
	"context"
	"errors"
	"maps"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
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
	saved := maps.Clone(roles)
	if saved == nil {
		saved = map[string]string{}
	}
	return newChooserModel(ChooserConfig{
		BaseURL:      "http://localhost:8080",
		Harness:      id,
		Model:        model,
		Harnesses:    []HarnessOption{{ID: id, Label: id, Installed: true, SupportsModelOverride: true}},
		ClaudeModels: roles,
		Notify:       func(string, bool) {},
		FetchModels: func(context.Context, string, string) ([]string, error) {
			return []string{"p/a", "p/b"}, nil
		},
		SaveClaudeModel: func(role, value string) (map[string]string, error) {
			if value == "" {
				delete(saved, role)
			} else {
				saved[role] = value
			}
			return maps.Clone(saved), nil
		},
	})
}

func TestChooserClaudeModelsOnlyForClaude(t *testing.T) {
	m := claudeChooser("claude", "p/main", nil)
	if view := m.View(); !strings.Contains(view, "Claude models  none set") || !strings.Contains(view, "/m/c/") {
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
	if m.phase != phaseClaudeModels || m.cfg.ClaudeModels["sonnet"] != "p/a" || m.currentModel() != "p/main" {
		t.Fatalf("phase = %v, roles = %v, main = %q", m.phase, m.cfg.ClaudeModels, m.currentModel())
	}
	for _, key := range []string{"x", "delete", "backspace"} {
		m.cfg.ClaudeModels, _ = m.cfg.SaveClaudeModel("sonnet", "p/a")
		got := press(m, key)
		if len(got.cfg.ClaudeModels) != 0 || got.currentModel() != "p/main" {
			t.Fatalf("%s: roles = %v, main = %q", key, got.cfg.ClaudeModels, got.currentModel())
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
		if m.phase != phaseSummary || m.currentModel() != "p/main" || len(m.cfg.ClaudeModels) != 0 {
			t.Errorf("%v: phase = %v, main = %q, roles = %v", keys, m.phase, m.currentModel(), m.cfg.ClaudeModels)
		}
	}
}

func TestChooserIgnoresLateModelFetch(t *testing.T) {
	m := claudeChooser("claude", "p/main", nil)
	next, fetch := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("m")})
	m = press(next.(chooserModel), "esc")
	next, _ = m.Update(fetch())
	if got := next.(chooserModel); got.phase != phaseSummary || got.currentModel() != "p/main" {
		t.Fatalf("phase = %v, main = %q", got.phase, got.currentModel())
	}
}

func TestChooserShowsErrorsInPopups(t *testing.T) {
	m := claudeChooser("claude", "p/main", nil)
	m.cfg.SaveClaudeModel = func(string, string) (map[string]string, error) { return nil, errors.New("disk full") }
	m.cfg.FetchModels = func(context.Context, string, string) ([]string, error) { return nil, errors.New("gateway down") }
	m = press(m, "c", "enter")
	if view := m.View(); !strings.Contains(view, "Model: opus") || !strings.Contains(view, "gateway down") {
		t.Fatalf("view = %q", view)
	}
	m = press(m, "z", "enter")
	if view := m.View(); m.phase != phaseClaudeModels || !strings.Contains(view, "disk full") {
		t.Fatalf("phase = %v, view = %q", m.phase, view)
	}
}

func TestChooserOpusplanBlocksStart(t *testing.T) {
	m := claudeChooser("claude", "opusplan", nil)
	m.summaryIdx = m.summaryIndexForAction(summaryActionLaunch)
	got := press(m, "enter")
	if got.done || got.phase != phaseClaudeModels || !strings.Contains(got.roleErr, "requires real opus and sonnet") {
		t.Fatalf("done = %v, phase = %v, err = %q", got.done, got.phase, got.roleErr)
	}
	m.cfg.ClaudeModels = map[string]string{"opus": "p/o", "sonnet": "p/s"}
	if got := press(m, "enter"); !got.done {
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
	if m, _ = update(m, stale()); m.filterInput.Value() != "b" || m.currentModel() != "p/b" {
		t.Fatalf("filter = %q, model = %q", m.filterInput.Value(), m.currentModel())
	}
}
