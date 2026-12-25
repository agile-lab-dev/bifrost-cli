package tui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/maximhq/bifrost/cli/internal/harness"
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
		m.height = msg.Height - m.cfg.ReservedRows
		if m.height < 10 {
			m.height = 10
		}
		return m, tea.ClearScreen

	case tea.KeyMsg:
		if m.warming {
			return m, nil
		}
		s := msg.String()
		if s == "ctrl+c" {
			m.quit = true
			return m, tea.Quit
		}
		if m.confirmingLogout {
			switch s {
			case "left", "h", "right", "l", "tab":
				if m.logoutConfirmIdx == 0 {
					m.logoutConfirmIdx = 1
				} else {
					m.logoutConfirmIdx = 0
				}
				return m, nil
			case "y", "Y":
				m.logoutRequested = true
				m.confirmingLogout = false
				return m, tea.Quit
			case "enter":
				if m.logoutConfirmIdx == 0 {
					m.logoutRequested = true
					m.confirmingLogout = false
					return m, tea.Quit
				}
				fallthrough
			case "n", "N", "q", "esc":
				m.confirmingLogout = false
				m.phase = m.logoutReturnPhase
				if m.phase == phaseVirtualKey {
					m.vkInput.Focus()
				}
				return m, nil
			default:
				return m, nil
			}
		}
		if s == "ctrl+b" && m.cfg.TabBarLine != nil {
			m.backToTabs = true
			return m, tea.Quit
		}
		canTriggerUpdate := strings.TrimSpace(m.cfg.UpdateVersion) != "" &&
			m.phase != phaseBaseURL &&
			m.phase != phaseVirtualKey &&
			m.phase != phaseModel &&
			m.phase != phaseWorktree
		if canTriggerUpdate && (s == "y" || s == "Y") {
			m.updateRequested = true
			return m, tea.Quit
		}
		// Only handle 'q' as quit when not in a text input phase
		if s == "q" && m.phase != phaseBaseURL && m.phase != phaseVirtualKey && m.phase != phaseModel && m.phase != phaseWorktree {
			m.quit = true
			return m, tea.Quit
		}

		switch m.phase {
		case phaseBaseURL:
			if s == "enter" {
				if strings.TrimSpace(m.baseInput.Value()) == "" {
					m.notify("base URL is required", true)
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

		case phaseVirtualKey:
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
				baseURL := strings.TrimSpace(m.baseInput.Value())
				if baseURL != "" {
					openBrowser(baseURL)
					m.notify("opened bifrost dashboard", false)
				}
				return m, nil
			}
			var cmd tea.Cmd
			m.vkInput, cmd = m.vkInput.Update(msg)
			return m, cmd

		case phaseHarness:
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

		case phaseModel:
			if m.loading {
				if s == "esc" {
					if m.returnToSummary {
						m.closePicker(m.mainModel)
						return m, nil
					}
					m.phase = phaseHarness
					return m, nil
				}
				return m, nil
			}

			if s == "esc" {
				if strings.TrimSpace(m.filterInput.Value()) != "" || m.filtered != nil || m.modelManualSelected || m.message != "" {
					m.filterInput.SetValue("")
					m.filtered = nil
					m.modelIdx = 0
					m.modelManualSelected = false
					m.message = ""
					m.loadErr = ""
					return m, nil
				}
				m.filterInput.Blur()
				if m.returnToSummary {
					m.closePicker(m.mainModel)
					return m, nil
				}
				m.phase = phaseHarness
				return m, nil
			}

			if s == "up" {
				visible := m.visibleModels()
				if m.modelManualSelected {
					m.modelManualSelected = false
					if len(visible) > 0 {
						m.modelIdx = len(visible) - 1
					}
					return m, nil
				}
				if m.modelIdx > 0 {
					m.modelIdx--
				} else if len(visible) > 0 {
					if m.manualModelName() != "" {
						m.modelManualSelected = true
					} else {
						m.modelIdx = len(visible) - 1
					}
				} else if m.manualModelName() != "" {
					m.modelManualSelected = true
				}
				return m, nil
			}
			if s == "down" {
				visible := m.visibleModels()
				if m.modelManualSelected {
					m.modelManualSelected = false
					m.modelIdx = 0
					return m, nil
				}
				if m.modelIdx < len(visible)-1 {
					m.modelIdx++
				} else if m.manualModelName() != "" {
					m.modelManualSelected = true
				} else {
					m.modelIdx = 0
				}
				return m, nil
			}

			if s == "enter" {
				model := ""
				if m.modelManualSelected {
					model = m.manualModelName()
				} else {
					model = m.currentModel()
				}
				if model == "" {
					model = m.manualModelName()
				}
				if model == "" {
					m.notify("select a model", true)
					return m, nil
				}
				if m.pickerRole != "" {
					m.setClaudeModel(m.pickerRole, model)
					model = m.mainModel
				}
				m.closePicker(model)
				return m, nil
			}

			// All other keys go to the filter input
			var cmd tea.Cmd
			m.filterInput, cmd = m.filterInput.Update(msg)
			m.filtered = filterModelIndices(m.models, m.filterInput.Value())
			m.modelIdx = 0
			m.modelManualSelected = false
			m.message = ""
			return m, cmd

		case phaseClaudeModels:
			roles := harness.ClaudeRoles()
			switch s {
			case "up", "k":
				m.roleIdx = (m.roleIdx + len(roles) - 1) % len(roles)
			case "down", "j":
				m.roleIdx = (m.roleIdx + 1) % len(roles)
			case "enter":
				m.roleErr = ""
				return m.openPicker(roles[m.roleIdx])
			case "x", "backspace", "delete":
				m.setClaudeModel(roles[m.roleIdx], "")
			case "esc":
				m.roleErr = ""
				m.phase = phaseSummary
			}
			return m, nil

		case phaseWorktree:
			if s == "enter" {
				m.worktreeInput.Blur()
				m.returnToSummary = false
				m.phase = phaseSummary
				return m, nil
			}
			if s == "esc" {
				m.worktreeInput.Blur()
				m.returnToSummary = false
				m.phase = phaseSummary
				return m, nil
			}
			var cmd tea.Cmd
			m.worktreeInput, cmd = m.worktreeInput.Update(msg)
			return m, cmd

		case phaseSummary:
			if m.summaryEditing {
				switch s {
				case "enter":
					if m.summaryEditAction == summaryActionBaseURL && strings.TrimSpace(m.baseInput.Value()) == "" {
						m.notify("base URL is required", true)
						return m, nil
					}
					m.summaryEditing = false
					m.summaryEditAction = 0
					m.summaryEditOriginal = ""
					m.baseInput.Blur()
					m.vkInput.Blur()
					return m, nil
				case "esc":
					if m.summaryEditAction == summaryActionVirtualKey {
						m.vkInput.SetValue(m.summaryEditOriginal)
					} else {
						m.baseInput.SetValue(m.summaryEditOriginal)
					}
					m.summaryEditing = false
					m.summaryEditAction = 0
					m.summaryEditOriginal = ""
					m.baseInput.Blur()
					m.vkInput.Blur()
					return m, nil
				}
				var cmd tea.Cmd
				if m.summaryEditAction == summaryActionVirtualKey {
					m.vkInput, cmd = m.vkInput.Update(msg)
				} else {
					m.baseInput, cmd = m.baseInput.Update(msg)
				}
				return m, cmd
			}

			if s == "up" || s == "k" {
				actions := m.summaryActions()
				if len(actions) > 0 {
					if m.summaryIdx > 0 {
						m.summaryIdx--
					} else {
						m.summaryIdx = len(actions) - 1
					}
				}
				return m, nil
			}
			if s == "down" || s == "j" {
				actions := m.summaryActions()
				if len(actions) > 0 {
					if m.summaryIdx < len(actions)-1 {
						m.summaryIdx++
					} else {
						m.summaryIdx = 0
					}
				}
				return m, nil
			}
			switch s {
			case "enter":
				return m.performSummaryAction(m.currentSummaryAction())
			case "u":
				m.summaryIdx = m.summaryIndexForAction(summaryActionBaseURL)
				m.summaryEditing = true
				m.summaryEditAction = summaryActionBaseURL
				m.summaryEditOriginal = m.baseInput.Value()
				m.baseInput.Focus()
				return m, nil
			case "v":
				m.summaryIdx = m.summaryIndexForAction(summaryActionVirtualKey)
				m.summaryEditing = true
				m.summaryEditAction = summaryActionVirtualKey
				m.summaryEditOriginal = m.vkInput.Value()
				m.vkInput.Focus()
				return m, nil
			case "a":
				if m.enterpriseSSOVisible() {
					return m.requestEnterpriseAuth()
				}
				return m, nil
			case "w":
				if m.currentHarness().SupportsWorktree {
					m.phase = phaseWorktree
					m.returnToSummary = true
					m.worktreeInput.Focus()
					return m, nil
				}
			case "h":
				m.phase = phaseHarness
				m.returnToSummary = true
				return m, nil
			case "m":
				if !m.currentHarness().SupportsModelOverride {
					m.notify(m.currentHarness().Label+" manages its own model selection", true)
					return m, nil
				}
				return m.openPicker("")
			case "c":
				if m.currentHarness().ID == "claude" {
					m.summaryIdx = m.summaryIndexForAction(summaryActionClaudeModels)
					m.phase = phaseClaudeModels
				}
				return m, nil
			case "d":
				baseURL := strings.TrimSpace(m.baseInput.Value())
				if baseURL != "" {
					openBrowser(baseURL)
					m.notify("opened bifrost dashboard", false)
				}
				return m, nil
			case "r":
				openBrowser(docsURL)
				m.notify("opened docs", false)
				return m, nil
			case "i":
				openBrowser(issuesURL)
				m.notify("opened GitHub issues", false)
				return m, nil
			case "s":
				openBrowser(repoURL)
				m.notify("opened GitHub repo", false)
				return m, nil
			case "esc":
				m.quit = true
				return m, tea.Quit
			}
		}

	case modelsMsg:
		if m.phase != phaseModel || msg.seq != m.fetchSeq {
			return m, nil // from a picker closed before its fetch finished
		}
		m.loading = false
		if msg.err != nil {
			m.loadErr = msg.err.Error()
			m.notify(m.loadErr, true)
			m.models = nil
		} else {
			m.models = msg.models
			if len(m.models) == 0 {
				m.loadErr = "no models found \u2014 type a model name manually"
				m.notify(m.loadErr, false)
			}
		}
		m.modelIdx = 0
		m.filtered = nil
		m.modelManualSelected = false
		m.filterInput.SetValue("")
		m.filterInput.Focus()
	}

	return m, nil
}
