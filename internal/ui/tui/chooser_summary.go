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

// openDashboard opens the gateway's web UI, if there is a base URL.
func (m *chooserModel) openDashboard() {
	baseURL := strings.TrimSpace(m.baseInput.Value())
	if baseURL != "" {
		openBrowser(baseURL)
		m.notify("opened bifrost dashboard", false)
	}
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
