package tui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

// Update implements tea.Model. It handles keyboard input for all chooser phases:
// base URL entry, virtual key entry, harness selection, model search/selection,
// worktree name entry, and launch summary.
func (m chooserModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case warmupDoneMsg:
		m.warming = false
		return m, nil

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		if m.height < 10 {
			m.height = 10
		}
		return m, tea.ClearScreen

	case tea.KeyMsg:
		return m.updateKey(msg)

	case modelsMsg:
		return m.applyModels(msg)
	}

	return m, nil
}

// updateKey handles a key, and drops the message and load error of a screen the
// key leaves.
func (m chooserModel) updateKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	next, cmd := m.dispatchKey(msg)
	if after, ok := next.(chooserModel); ok && after.phase != m.phase {
		after.message, after.loadErr, after.urlRejected = "", "", false
		next = after
	}
	return next, cmd
}

// dispatchKey handles the keys that several phases share and passes the others to
// the current phase.
func (m chooserModel) dispatchKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.warming {
		return m, nil
	}
	s := msg.String()
	if s == "ctrl+c" {
		m.quit = true
		return m, tea.Quit
	}
	if m.confirmingLogout {
		return m.updateLogoutConfirm(s)
	}
	textPhase := m.phase == phaseBaseURL || m.phase == phaseVirtualKey || m.phase == phaseModel || m.phase == phaseWorktree || m.summaryEditing
	canTriggerUpdate := strings.TrimSpace(m.cfg.UpdateVersion) != "" && !textPhase
	if canTriggerUpdate && (s == "y" || s == "Y") {
		m.updateRequested = true
		return m, tea.Quit
	}
	// Only handle 'q' as quit when not in a text input phase
	if s == "q" && !textPhase {
		m.quit = true
		return m, tea.Quit
	}

	switch m.phase {
	case phaseBaseURL:
		return m.updateBaseURL(msg)
	case phaseVirtualKey:
		return m.updateVirtualKey(msg)
	case phaseHarness:
		return m.updateHarness(s)
	case phaseModel:
		return m.updateModelPicker(msg)
	case phaseClaudeModels:
		return m.updateClaudeModels(s)
	case phaseWorktree:
		return m.updateWorktree(msg)
	case phaseSummary:
		return m.updateSummary(msg)
	}
	return m, nil
}

// updateBaseURL handles a key in the base URL entry.
func (m chooserModel) updateBaseURL(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	s := msg.String()
	if s == "enter" {
		if strings.TrimSpace(m.baseInput.Value()) == "" {
			m.urlRejected = true
			return m, nil
		}
		m.baseInput.Blur()
		if m.returnToSummary {
			m.returnToSummary = false
			m.phase = phaseSummary
			return m, nil
		}
		m.phase = phaseVirtualKey
		m.vkInput.Focus()
		return m, nil
	}
	if s == "esc" && m.returnToSummary {
		m.returnToSummary = false
		m.baseInput.Blur()
		m.phase = phaseSummary
		return m, nil
	}
	var cmd tea.Cmd
	m.baseInput, cmd = m.baseInput.Update(msg)
	return m, cmd
}

// updateVirtualKey handles a key in the virtual key entry.
func (m chooserModel) updateVirtualKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	s := msg.String()
	if s == "f2" && m.enterpriseSSOVisible() {
		return m.requestEnterpriseAuth()
	}
	if s == "enter" {
		m.vkInput.Blur()
		if m.returnToSummary {
			m.returnToSummary = false
			m.phase = phaseSummary
			return m, nil
		}
		m.phase = phaseHarness
		return m, nil
	}
	if s == "esc" {
		m.vkInput.Blur()
		if m.returnToSummary {
			m.returnToSummary = false
			m.phase = phaseSummary
			return m, nil
		}
		m.phase = phaseBaseURL
		m.baseInput.Focus()
		return m, nil
	}
	if s == "f1" {
		m.openDashboard()
		return m, nil
	}
	var cmd tea.Cmd
	m.vkInput, cmd = m.vkInput.Update(msg)
	return m, cmd
}

// updateHarness handles a key in the harness list.
func (m chooserModel) updateHarness(s string) (tea.Model, tea.Cmd) {
	if s == "up" || s == "k" {
		if m.harnessIdx > 0 {
			m.harnessIdx--
		}
		return m, nil
	}
	if s == "down" || s == "j" {
		if m.harnessIdx < len(m.cfg.Harnesses)-1 {
			m.harnessIdx++
		}
		return m, nil
	}
	if s == "enter" {
		selected := m.currentHarness()
		if !selected.Installed {
			m.installHarness = true
			return m, tea.Quit
		}
		if m.returnToSummary {
			m.returnToSummary = false
			m.phase = phaseSummary
			return m, nil
		}
		m.phase = phaseModel
		m.loading = true
		m.loadErr = ""
		m.models = nil
		m.filtered = nil
		m.filterInput.SetValue("")
		cmd := m.fetchModelsCmd()
		return m, cmd
	}
	if s == "esc" {
		if m.returnToSummary {
			m.returnToSummary = false
			m.phase = phaseSummary
			return m, nil
		}
		m.phase = phaseVirtualKey
		m.vkInput.Focus()
		return m, nil
	}
	return m, nil
}

// updateWorktree handles a key in the worktree name entry.
func (m chooserModel) updateWorktree(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	s := msg.String()
	if s == "enter" || s == "esc" {
		m.worktreeInput.Blur()
		m.returnToSummary = false
		m.phase = phaseSummary
		return m, nil
	}
	var cmd tea.Cmd
	m.worktreeInput, cmd = m.worktreeInput.Update(msg)
	return m, cmd
}

// applyModels shows the outcome of the model picker's fetch.
func (m chooserModel) applyModels(msg modelsMsg) (tea.Model, tea.Cmd) {
	if m.phase != phaseModel || msg.seq != m.fetchSeq {
		return m, nil // from a picker closed before its fetch finished
	}
	m.loading = false
	if msg.err != nil {
		m.loadErr = msg.err.Error()
		m.models = nil
	} else {
		m.models = msg.models
		if len(m.models) == 0 {
			m.loadErr = "no models found \u2014 type a model name manually"
		}
	}
	m.modelIdx = 0
	m.filtered = nil
	m.modelManualSelected = false
	m.filterInput.SetValue("")
	m.filterInput.Focus()
	return m, nil
}
