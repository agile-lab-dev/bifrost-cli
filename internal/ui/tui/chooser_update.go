package tui

import (
	"strings"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
)

// Update implements tea.Model. It handles keyboard input for all chooser phases:
// base URL entry, virtual key entry, harness selection, model search/selection,
// and launch summary.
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

	case gatewayMsg:
		next, cmd := m.applyGateway(msg)
		return next, cmd

	case versionsMsg:
		return m.applyVersions(msg), nil

	case updateMsg:
		m.cfg.UpdateVersion = msg.version
		return m, nil

	case spinner.TickMsg:
		next, cmd := m.applyTick(msg)
		return next, cmd

	case modelsMsg:
		if m.phase == phaseProject {
			next, cmd := m.applyProjectCheck(msg)
			return next, cmd
		}
		return m.applyModels(msg), nil

	case worktreesMsg:
		next, cmd := m.applyWorktrees(msg)
		return next, cmd

	case openedMsg:
		m.message = msg.notice
		return m, nil
	}

	return m, nil
}

// updateKey handles a key, and drops the message and load error of a screen the
// key leaves. Any key drops a start that waits for the gateway; enter on Start
// queues it again.
func (m chooserModel) updateKey(msg tea.KeyMsg) (chooserModel, tea.Cmd) {
	m.startQueued = false
	next, cmd := m.dispatchKey(msg)
	if next.phase != m.phase {
		next.message, next.failure, next.loadErr, next.urlRejected = "", "", "", false
	}
	if next.chosen.BaseURL != m.chosen.BaseURL || next.chosen.VirtualKey != m.chosen.VirtualKey || next.chosen.Project != m.chosen.Project {
		if next.chosen.BaseURL != m.chosen.BaseURL {
			next.gateway.SSO = false // what the other gateway offered
		}
		checked, check := next.recheck()
		return checked, tea.Batch(cmd, check)
	}
	return next.leaveRejected(), cmd
}

// phaseFields are the phases that edit one text field.
func phaseFields() map[chooserPhase]textField {
	return map[chooserPhase]textField{phaseBaseURL: fieldBaseURL, phaseVirtualKey: fieldVirtualKey}
}

// open shows a phase with a draft of the current choice.
func (m chooserModel) open(phase chooserPhase) chooserModel {
	m.phase = phase
	if field, ok := phaseFields()[phase]; ok {
		return m.openField(field)
	}
	switch phase {
	case phaseHarness:
		m.harnessIdx = m.chosenHarnessIdx()
	case phaseWorktreeList:
		m = m.clearWorktreeFilter()
	}
	return m
}

// step closes a popup, or moves to the first-run phase.
func (m chooserModel) step(phase chooserPhase) chooserModel {
	if m.returnTo != phaseNone {
		m.phase, m.returnTo = m.returnTo, phaseNone
		return m
	}
	return m.open(phase)
}

// dispatchKey handles the keys that several phases share and passes the others to
// the current phase.
func (m chooserModel) dispatchKey(msg tea.KeyMsg) (chooserModel, tea.Cmd) {
	if m.warming {
		return m, nil
	}
	s := msg.String()
	if s == "ctrl+c" {
		return m.leave(ExitDiscard)
	}
	if m.checking {
		return m, nil
	}
	if m.prompt != promptNone {
		return m.updatePrompt(s)
	}
	if strings.TrimSpace(m.cfg.UpdateVersion) != "" && !m.typing() && (s == "y" || s == "Y") {
		return m.leave(ExitUpdate)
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
	case phaseWorktreeList:
		return m.updateWorktreeList(msg)
	case phaseWorktreeName:
		return m.updateWorktreeName(msg)
	case phaseWorktreeBase:
		return m.updateWorktreeBase(msg)
	case phaseProject:
		return m.updateProjectPicker(msg)
	case phaseSummary:
		return m.updateSummary(msg)
	}
	return m, nil
}

// typing reports whether letters go to a text input.
func (m chooserModel) typing() bool {
	switch m.phase {
	case phaseBaseURL, phaseVirtualKey, phaseModel, phaseWorktreeList, phaseWorktreeName, phaseWorktreeBase, phaseProject:
		return true
	}
	return m.editing != fieldNone
}

// updateBaseURL handles a key in the first-run base URL entry.
func (m chooserModel) updateBaseURL(msg tea.KeyMsg) (chooserModel, tea.Cmd) {
	if msg.String() == "enter" {
		next, ok := m.keepField(fieldBaseURL)
		if !ok {
			return next, nil
		}
		return next.open(phaseVirtualKey), nil
	}
	return m.typeInField(fieldBaseURL, msg)
}

// updateVirtualKey handles a key in the first-run virtual key entry.
func (m chooserModel) updateVirtualKey(msg tea.KeyMsg) (chooserModel, tea.Cmd) {
	switch msg.String() {
	case "enter":
		m, _ = m.keepField(fieldVirtualKey)
		return m.open(phaseHarness), nil
	case "esc":
		return m.closeField(fieldVirtualKey).open(phaseBaseURL), nil
	case "f1":
		return m, m.openDashboard()
	case "f2":
		if m.enterpriseSSOVisible() {
			return m.requestEnterpriseAuth()
		}
	}
	return m.typeInField(fieldVirtualKey, msg)
}

// updateHarness handles a key in the harness list.
func (m chooserModel) updateHarness(s string) (chooserModel, tea.Cmd) {
	switch s {
	case "up", "k":
		m.harnessIdx = max(0, m.harnessIdx-1)
	case "down", "j":
		m.harnessIdx = max(0, min(len(m.cfg.Harnesses)-1, m.harnessIdx+1))
	case "enter":
		picked := m.harnessAt(m.harnessIdx)
		action := m.currentSummaryAction()
		m.chosen.Harness = picked.ID
		m.summaryIdx = m.summaryIndexForAction(action) // agents differ in rows
		if !picked.Installed {
			return m.leave(ExitInstall)
		}
		if m.returnTo != phaseNone {
			return m.step(phaseSummary), nil
		}
		return m.openPicker("")
	case "esc", "q":
		return m.step(phaseVirtualKey), nil
	}
	return m, nil
}

// applyModels shows the outcome of the model picker's fetch.
func (m chooserModel) applyModels(msg modelsMsg) chooserModel {
	if m.phase != phaseModel || msg.seq != m.fetchSeq {
		return m // from a picker closed before its fetch finished
	}
	m = m.clearSearch()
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
	m.filterInput.Focus()
	return m
}
