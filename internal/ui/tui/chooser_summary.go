package tui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/maximhq/bifrost/cli/internal/harness"
)

type summaryAction int

const (
	summaryActionLaunch summaryAction = iota
	summaryActionBaseURL
	summaryActionVirtualKey
	summaryActionEnterpriseSSO
	summaryActionWorktree
	summaryActionHarness
	summaryActionModel
	summaryActionClaudeModels
	summaryActionDashboard
	summaryActionDocs
	summaryActionIssues
	summaryActionRepo
	summaryActionQuit
)

// summaryActions returns the Ready-screen rows in the same order they are
// rendered, so arrow navigation follows the visible sequence.
func (m chooserModel) summaryActions() []summaryAction {
	ho := m.currentHarness()
	actions := []summaryAction{
		summaryActionBaseURL,
		summaryActionHarness,
	}
	if ho.SupportsModelOverride {
		actions = append(actions, summaryActionModel)
	}
	if ho.ID == "claude" {
		actions = append(actions, summaryActionClaudeModels)
	}
	if m.enterpriseSSOVisible() {
		actions = append(actions, summaryActionEnterpriseSSO)
	}
	actions = append(actions, summaryActionVirtualKey)
	if ho.SupportsWorktree {
		actions = append(actions, summaryActionWorktree)
	}
	actions = append(actions,
		summaryActionLaunch,
		summaryActionDashboard,
		summaryActionDocs,
		summaryActionIssues,
		summaryActionRepo,
		summaryActionQuit,
	)
	return actions
}

// currentSummaryAction returns the action highlighted on the Ready screen.
func (m chooserModel) currentSummaryAction() summaryAction {
	actions := m.summaryActions()
	if len(actions) == 0 {
		return summaryActionLaunch
	}
	if m.summaryIdx < 0 {
		return actions[0]
	}
	if m.summaryIdx >= len(actions) {
		return actions[len(actions)-1]
	}
	return actions[m.summaryIdx]
}

// summaryIndexForAction returns the Ready-screen row index for an action.
func (m chooserModel) summaryIndexForAction(action summaryAction) int {
	for i, candidate := range m.summaryActions() {
		if candidate == action {
			return i
		}
	}
	return 0
}

// performSummaryAction executes the highlighted Ready-screen action.
func (m chooserModel) performSummaryAction(action summaryAction) (tea.Model, tea.Cmd) {
	switch action {
	case summaryActionLaunch:
		if m.currentHarness().ID == "claude" {
			if _, err := harness.ResolveClaudeModels(m.currentModel(), m.cfg.ClaudeModels); err != nil {
				m.phase = phaseClaudeModels
				m.roleErr = err.Error()
				return m, nil
			}
		}
		m.done = true
		return m, tea.Quit
	case summaryActionBaseURL, summaryActionVirtualKey:
		m.startSummaryEdit(action)
		return m, nil
	case summaryActionEnterpriseSSO:
		return m.requestEnterpriseAuth()
	case summaryActionWorktree:
		if m.currentHarness().SupportsWorktree {
			m.phase = phaseWorktree
			m.returnToSummary = true
			m.worktreeInput.Focus()
		}
		return m, nil
	case summaryActionHarness:
		m.phase = phaseHarness
		m.returnToSummary = true
		return m, nil
	case summaryActionModel:
		if !m.currentHarness().SupportsModelOverride {
			m.notify(m.currentHarness().Label+" manages its own model selection", true)
			return m, nil
		}
		return m.openPicker("")
	case summaryActionClaudeModels:
		m.phase = phaseClaudeModels
		return m, nil
	case summaryActionDashboard:
		m.openDashboard()
		return m, nil
	case summaryActionDocs:
		openBrowser(docsURL)
		m.notify("opened docs", false)
		return m, nil
	case summaryActionIssues:
		openBrowser(issuesURL)
		m.notify("opened GitHub issues", false)
		return m, nil
	case summaryActionRepo:
		openBrowser(repoURL)
		m.notify("opened GitHub repo", false)
		return m, nil
	case summaryActionQuit:
		m.quit = true
		return m, tea.Quit
	default:
		return m, nil
	}
}

// startSummaryEdit edits the base URL or the virtual key in place on the Ready
// screen.
func (m *chooserModel) startSummaryEdit(action summaryAction) {
	input := &m.baseInput
	if action == summaryActionVirtualKey {
		input = &m.vkInput
	}
	m.summaryEditing = true
	m.summaryEditAction = action
	m.summaryEditOriginal = input.Value()
	input.Focus()
}

// endSummaryEdit leaves the in-place edit.
func (m *chooserModel) endSummaryEdit() {
	m.summaryEditing = false
	m.summaryEditAction = 0
	m.summaryEditOriginal = ""
	m.baseInput.Blur()
	m.vkInput.Blur()
}

// openDashboard opens the gateway's web UI, if there is a base URL.
func (m *chooserModel) openDashboard() {
	baseURL := strings.TrimSpace(m.baseInput.Value())
	if baseURL != "" {
		openBrowser(baseURL)
		m.notify("opened bifrost dashboard", false)
	}
}

// updateLogoutConfirm handles a key in the sign-out confirmation.
func (m chooserModel) updateLogoutConfirm(s string) (tea.Model, tea.Cmd) {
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

// updateSummary handles a key on the Ready screen.
func (m chooserModel) updateSummary(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.summaryEditing {
		return m.updateSummaryEdit(msg)
	}
	s := msg.String()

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
	return m.updateSummaryShortcut(s)
}

// updateSummaryEdit handles a key while a row is edited in place.
func (m chooserModel) updateSummaryEdit(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	s := msg.String()
	switch s {
	case "enter":
		if m.summaryEditAction == summaryActionBaseURL && strings.TrimSpace(m.baseInput.Value()) == "" {
			m.notify("base URL is required", true)
			return m, nil
		}
		m.endSummaryEdit()
		return m, nil
	case "esc":
		if m.summaryEditAction == summaryActionVirtualKey {
			m.vkInput.SetValue(m.summaryEditOriginal)
		} else {
			m.baseInput.SetValue(m.summaryEditOriginal)
		}
		m.endSummaryEdit()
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

// updateSummaryShortcut runs the Ready screen's single-key actions.
func (m chooserModel) updateSummaryShortcut(s string) (tea.Model, tea.Cmd) {
	switch s {
	case "enter":
		return m.performSummaryAction(m.currentSummaryAction())
	case "u":
		m.summaryIdx = m.summaryIndexForAction(summaryActionBaseURL)
		m.startSummaryEdit(summaryActionBaseURL)
		return m, nil
	case "v":
		m.summaryIdx = m.summaryIndexForAction(summaryActionVirtualKey)
		m.startSummaryEdit(summaryActionVirtualKey)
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
		m.openDashboard()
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
	return m, nil
}

// enterpriseSignedIn reports whether the stored SSO session belongs to the
// unchanged profile URL currently shown in the chooser.
func (m chooserModel) enterpriseSignedIn() bool {
	return m.cfg.AgentSignedIn &&
		strings.TrimSpace(m.baseInput.Value()) == strings.TrimSpace(m.cfg.BaseURL)
}

// enterpriseSSOVisible keeps browser authentication out of gateways that do
// not advertise support for it. A stored session remains visible even when
// capability discovery later fails so the user can still sign out locally.
func (m chooserModel) enterpriseSSOVisible() bool {
	return m.enterpriseSignedIn() ||
		(m.cfg.EnterpriseSSOAvailable &&
			strings.TrimSpace(m.baseInput.Value()) == strings.TrimSpace(m.cfg.BaseURL))
}

// requestEnterpriseAuth starts login outside Bubble Tea or opens the in-place
// confirmation required before returning a logout request to the application.
func (m chooserModel) requestEnterpriseAuth() (tea.Model, tea.Cmd) {
	if !m.enterpriseSSOVisible() {
		return m, nil
	}
	if m.enterpriseSignedIn() {
		m.logoutReturnPhase = m.phase
		m.confirmingLogout = true
		m.logoutConfirmIdx = 1
		m.phase = phaseSummary
		m.vkInput.Blur()
		return m, nil
	}
	m.loginRequested = true
	return m, tea.Quit
}
