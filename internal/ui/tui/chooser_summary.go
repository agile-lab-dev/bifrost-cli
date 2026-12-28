package tui

import (
	"slices"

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
	summaryActionQuitSave
	summaryActionQuitDiscard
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
		summaryActionQuitSave,
		summaryActionQuitDiscard,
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

// links are the web pages the Ready screen opens.
func links() map[summaryAction]struct{ url, name string } {
	return map[summaryAction]struct{ url, name string }{
		summaryActionDocs:   {docsURL, "docs"},
		summaryActionIssues: {issuesURL, "GitHub issues"},
		summaryActionRepo:   {repoURL, "GitHub repo"},
	}
}

// performSummaryAction executes the highlighted Ready-screen action.
func (m chooserModel) performSummaryAction(action summaryAction) (chooserModel, tea.Cmd) {
	switch action {
	case summaryActionLaunch:
		if m.currentHarness().ID == "claude" {
			if _, err := harness.ResolveClaudeModels(m.chosen.model, m.chosen.claudeModels); err != nil {
				m.phase = phaseClaudeModels
				m.roleErr = err.Error()
				return m, nil
			}
		}
		return m.leave(ExitLaunch)
	case summaryActionBaseURL:
		return m.editInPlace(fieldBaseURL), nil
	case summaryActionVirtualKey:
		return m.editInPlace(fieldVirtualKey), nil
	case summaryActionEnterpriseSSO:
		return m.requestEnterpriseAuth()
	case summaryActionWorktree:
		if m.currentHarness().SupportsWorktree {
			m.returnToSummary = true
			return m.open(phaseWorktree), nil
		}
		return m, nil
	case summaryActionHarness:
		m.returnToSummary = true
		return m.open(phaseHarness), nil
	case summaryActionModel:
		if !m.currentHarness().SupportsModelOverride {
			m.message = m.currentHarness().Label + " manages its own model selection"
			return m, nil
		}
		m.returnToSummary = true
		return m.openPicker("")
	case summaryActionClaudeModels:
		m.phase = phaseClaudeModels
		return m, nil
	case summaryActionDashboard:
		return m, m.openDashboard()
	case summaryActionQuitSave:
		return m.leave(ExitSave)
	case summaryActionQuitDiscard:
		return m.leave(ExitDiscard)
	}
	if link, ok := links()[action]; ok {
		return m, m.commands.openURL(link.url, link.name)
	}
	return m, nil
}

// editInPlace edits a field on its Ready-screen row.
func (m chooserModel) editInPlace(field textField) chooserModel {
	m.editing = field
	return m.openField(field)
}

// openDashboard opens the gateway's web UI, if there is a base URL.
func (m chooserModel) openDashboard() tea.Cmd {
	if m.chosen.baseURL == "" {
		return nil
	}
	return m.commands.openURL(m.chosen.baseURL, "bifrost dashboard")
}

// updateSummary handles a key on the Ready screen.
func (m chooserModel) updateSummary(msg tea.KeyMsg) (chooserModel, tea.Cmd) {
	if m.editing != fieldNone {
		return m.updateSummaryEdit(msg)
	}
	rows := len(m.summaryActions())
	switch s := msg.String(); s {
	case "up", "k":
		m.summaryIdx = (m.summaryIdx + rows - 1) % rows
		return m, nil
	case "down", "j":
		m.summaryIdx = (m.summaryIdx + 1) % rows
		return m, nil
	default:
		return m.updateSummaryShortcut(s)
	}
}

// updateSummaryEdit handles a key while a row is edited in place.
func (m chooserModel) updateSummaryEdit(msg tea.KeyMsg) (chooserModel, tea.Cmd) {
	switch msg.String() {
	case "enter":
		next, ok := m.keepField(m.editing)
		if ok {
			next.editing = fieldNone
		}
		return next, nil
	case "esc":
		m = m.closeField(m.editing)
		m.editing = fieldNone
		return m, nil
	}
	return m.typeInField(m.editing, msg)
}

// updateSummaryShortcut runs the Ready screen's single-key actions.
func (m chooserModel) updateSummaryShortcut(s string) (chooserModel, tea.Cmd) {
	for _, key := range readyKeys() {
		if key.run != nil && slices.Contains(key.keys, s) {
			return key.run(m)
		}
	}
	return m, nil
}

// enterpriseSignedIn reports whether the stored SSO session belongs to the
// unchanged profile URL currently shown in the chooser.
func (m chooserModel) enterpriseSignedIn() bool {
	return m.cfg.AgentSignedIn && m.chosen.baseURL == m.saved.baseURL
}

// enterpriseSSOVisible keeps browser authentication out of gateways that do
// not advertise support for it. A stored session remains visible even when
// capability discovery later fails so the user can still sign out locally.
func (m chooserModel) enterpriseSSOVisible() bool {
	return m.enterpriseSignedIn() ||
		(m.cfg.EnterpriseSSOAvailable && m.chosen.baseURL == m.saved.baseURL)
}

// requestEnterpriseAuth starts login outside Bubble Tea or opens the in-place
// confirmation required before returning a logout request to the application.
func (m chooserModel) requestEnterpriseAuth() (chooserModel, tea.Cmd) {
	if !m.enterpriseSSOVisible() {
		return m, nil
	}
	if m.enterpriseSignedIn() {
		return m.ask(promptSignOut), nil
	}
	return m.leave(ExitLogin)
}
