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
	summaryActionHarness
	summaryActionModel
	summaryActionClaudeModels
	summaryActionWorktree
	summaryActionProject
	summaryActionDashboard
	summaryActionDocs
	summaryActionIssues
	summaryActionRepo
	summaryActionQuitSave
	summaryActionQuitDiscard
)

// summarySection groups the rows of the Ready screen under a heading.
type summarySection int

const (
	sectionStart summarySection = iota // the button on top, without a heading
	sectionAgent
	sectionGateway
	sectionLinks // side by side
	sectionExits // below them, one per line
)

// summaryRow is one row of the Ready screen.
type summaryRow struct {
	action  summaryAction
	section summarySection
	key     string // the letter that runs the row; readyKeys binds it
	label   string
	// shown is nil for a row that every agent has.
	shown func(chooserModel) bool
	// inert reports a row that is shown but cannot be highlighted.
	inert func(chooserModel) bool
	// requires lists what must be met before the row can be used.
	requires []prerequisite
	// waits lets the row be run while a prerequisite is pending: it then runs
	// once the prerequisite is met.
	waits bool
	value func(chooserModel, chooserStyles) string
	// note is written under the row.
	note func(chooserModel, chooserStyles) string
	run  func(chooserModel) (chooserModel, tea.Cmd)
}

// summaryRows lists the Ready screen's rows from top to bottom.
func summaryRows() []summaryRow {
	gateway := []prerequisite{gatewayAccess()}
	return []summaryRow{
		{action: summaryActionLaunch, section: sectionStart, label: "Start", requires: gateway, waits: true, run: chooserModel.launch},
		{
			action: summaryActionWorktree, section: sectionAgent, key: "w", label: "Worktree", requires: gateway,
			shown: chooserModel.showsWorktreeRow, value: chooserModel.worktreeSummary, run: chooserModel.openWorktreeList,
		},
		{
			// It requires no gateway: a refused project is changed here.
			action: summaryActionProject, section: sectionAgent, key: "p", label: "Project",
			shown: chooserModel.showsProjectRow, value: chooserModel.projectSummary, run: chooserModel.openProjectPicker,
		},
		{
			action: summaryActionHarness, section: sectionAgent, key: "h", label: "Harness", requires: gateway,
			value: chooserModel.harnessSummary, run: chooserModel.changeHarness,
		},
		{
			action: summaryActionModel, section: sectionAgent, key: "m", label: "Model", requires: gateway,
			value: chooserModel.modelSummary, note: chooserModel.modelWarning, inert: chooserModel.modelManaged, run: chooserModel.changeModel,
		},
		{
			action: summaryActionClaudeModels, section: sectionAgent, key: "c", label: "Claude models", requires: gateway,
			shown: chooserModel.isClaude, value: chooserModel.claudeRolesSummary, run: chooserModel.showClaudeModels,
		},
		{
			action: summaryActionBaseURL, section: sectionGateway, key: "u", label: "Base URL",
			value: chooserModel.baseURLSummary, run: editRow(fieldBaseURL),
		},
		{
			action: summaryActionEnterpriseSSO, section: sectionGateway, key: "a", label: "Enterprise SSO", shown: chooserModel.showsSSORow,
			inert: func(m chooserModel) bool { return !m.enterpriseSSOVisible() },
			value: chooserModel.enterpriseSSOSummary, run: chooserModel.requestEnterpriseAuth,
		},
		{
			action: summaryActionVirtualKey, section: sectionGateway, key: "v", label: "Virtual key",
			value: chooserModel.virtualKeySummary, run: editRow(fieldVirtualKey),
		},
		{
			action: summaryActionDashboard, section: sectionLinks, key: "d", label: "Dashboard",
			run: func(m chooserModel) (chooserModel, tea.Cmd) { return m, m.openDashboard() },
		},
		linkRow(summaryActionDocs, "r", "Docs", docsURL, "docs"),
		linkRow(summaryActionIssues, "i", "Report issue", issuesURL, "GitHub issues"),
		linkRow(summaryActionRepo, "s", "Star", repoURL, "GitHub repo"),
		quitSaveRow(),
		exitRow(summaryActionQuitDiscard, "q", "Quit & Discard", ExitDiscard),
	}
}

// linkRow is a row that opens url.
func linkRow(action summaryAction, key, label, url, name string) summaryRow {
	return summaryRow{
		action: action, section: sectionLinks, key: key, label: label,
		run: func(m chooserModel) (chooserModel, tea.Cmd) { return m, m.commands.openURL(url, name) },
	}
}

// exitRow is a row that ends the chooser.
func exitRow(action summaryAction, key, label string, exit Exit) summaryRow {
	return summaryRow{
		action: action, section: sectionExits, key: key, label: label,
		run: func(m chooserModel) (chooserModel, tea.Cmd) { return m.leave(exit) },
	}
}

// quitSaveRow is the Quit & Save row.
func quitSaveRow() summaryRow {
	row := exitRow(summaryActionQuitSave, "x", "Quit & Save", ExitSave)
	return row
}

// editRow edits field on its row.
func editRow(field textField) func(chooserModel) (chooserModel, tea.Cmd) {
	return func(m chooserModel) (chooserModel, tea.Cmd) {
		m.editing = field
		return m.openField(field), nil
	}
}

// visibleRows returns the rows the current agent and gateway have.
func (m chooserModel) visibleRows() []summaryRow {
	return slices.DeleteFunc(summaryRows(), func(row summaryRow) bool { return row.shown != nil && !row.shown(m) })
}

// summaryActions returns the rows that can be highlighted, top to bottom.
func (m chooserModel) summaryActions() []summaryAction {
	var actions []summaryAction
	for _, row := range m.visibleRows() {
		if (row.inert == nil || !row.inert(m)) && (!m.disabled(row) || m.canWait(row)) {
			actions = append(actions, row.action)
		}
	}
	return actions
}

// currentSummaryAction returns the action highlighted on the Ready screen.
func (m chooserModel) currentSummaryAction() summaryAction {
	actions := m.summaryActions()
	return actions[max(0, min(m.summaryIdx, len(actions)-1))]
}

// summaryIndexForAction returns the Ready-screen row index for an action.
func (m chooserModel) summaryIndexForAction(action summaryAction) int {
	return max(0, slices.Index(m.summaryActions(), action))
}

// canWait reports a row that can be run now and runs once its prerequisites are met.
func (m chooserModel) canWait(row summaryRow) bool { return row.waits && m.readiness(row) == pending }

// performSummaryAction runs the row of action, or queues it.
func (m chooserModel) performSummaryAction(action summaryAction) (chooserModel, tea.Cmd) {
	for _, row := range summaryRows() {
		switch {
		case row.action != action || (row.shown != nil && !row.shown(m)):
		case !m.disabled(row):
			return row.run(m)
		case m.canWait(row):
			m.startQueued = true
			return m, nil
		}
	}
	return m, nil
}

// launch starts the agent, unless its Claude role models do not resolve.
func (m chooserModel) launch() (chooserModel, tea.Cmd) {
	if m.isClaude() {
		if _, err := harness.ResolveClaudeModels(m.chosen.Model, m.chosen.ClaudeModels); err != nil {
			m.phase = phaseClaudeModels
			m.roleErr = err.Error()
			return m, nil
		}
	}
	return m.leave(ExitLaunch)
}

// changeHarness opens the agent list over the Ready screen.
func (m chooserModel) changeHarness() (chooserModel, tea.Cmd) {
	m.returnTo = phaseSummary
	return m.open(phaseHarness), nil
}

// changeModel opens the model picker, unless the agent picks its own model.
func (m chooserModel) changeModel() (chooserModel, tea.Cmd) {
	if m.modelManaged() {
		m.message = m.currentHarness().Label + " manages its own model selection"
		return m, nil
	}
	m.returnTo = phaseSummary
	return m.openPicker("")
}

// showClaudeModels opens the role models popup.
func (m chooserModel) showClaudeModels() (chooserModel, tea.Cmd) {
	m.phase = phaseClaudeModels
	return m, nil
}

func (m chooserModel) isClaude() bool { return m.currentHarness().ID == "claude" }

func (m chooserModel) modelManaged() bool { return !m.currentHarness().SupportsModelOverride }

// openDashboard opens the gateway's web UI, if there is a base URL.
func (m chooserModel) openDashboard() tea.Cmd {
	if m.chosen.BaseURL == "" {
		return nil
	}
	return m.commands.openURL(m.chosen.BaseURL, "bifrost dashboard")
}

// updateSummary handles a key on the Ready screen.
func (m chooserModel) updateSummary(msg tea.KeyMsg) (chooserModel, tea.Cmd) {
	if m.editing != fieldNone {
		return m.updateSummaryEdit(msg)
	}
	rows := len(m.summaryActions())
	switch s := msg.String(); s {
	case "up", "k":
		m.summaryIdx = wrap(m.summaryIdx, -1, rows)
		return m, nil
	case "down", "j":
		m.summaryIdx = wrap(m.summaryIdx, 1, rows)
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
	return m.cfg.AgentSignedIn && m.chosen.BaseURL == m.saved.BaseURL
}

// enterpriseSSOVisible keeps browser authentication out of gateways that do
// not advertise support for it. A stored session remains visible even when
// capability discovery later fails so the user can still sign out locally.
func (m chooserModel) enterpriseSSOVisible() bool {
	saved := m.chosen.BaseURL == m.saved.BaseURL
	return m.gateway.SSO || saved && (m.cfg.AgentSignedIn || m.cfg.EnterpriseSSOAvailable)
}

// showsSSORow keeps the row while the gateway is asked and after it says no, so
// that the answer moves nothing.
func (m chooserModel) showsSSORow() bool {
	return m.enterpriseSSOVisible() || m.gateway.Status != GatewayUnchecked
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
