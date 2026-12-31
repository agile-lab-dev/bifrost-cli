package tui

import (
	"slices"

	tea "github.com/charmbracelet/bubbletea"
)

// readyKey is a single-key action of the Ready screen. The docs list them.
type readyKey struct {
	keys   []string
	action string
	// run is nil for a key that Update handles before the screen does.
	run func(chooserModel) (chooserModel, tea.Cmd)
}

// readyKeys lists the Ready screen's keys in the order of the docs.
func readyKeys() []readyKey {
	return []readyKey{
		{[]string{"enter"}, "Run the selected row", func(m chooserModel) (chooserModel, tea.Cmd) {
			return m.performSummaryAction(m.currentSummaryAction())
		}},
		{[]string{"u"}, "Edit the gateway URL", selectRow(summaryActionBaseURL)},
		{[]string{"v"}, "Edit the virtual key", selectRow(summaryActionVirtualKey)},
		{[]string{"a"}, "Enterprise SSO sign-in or sign-out, when the gateway offers it", perform(summaryActionEnterpriseSSO)},
		{[]string{"h"}, "Change the coding agent", perform(summaryActionHarness)},
		{[]string{"m"}, "Change the model", perform(summaryActionModel)},
		{[]string{"c"}, "Claude Code models per role", selectRow(summaryActionClaudeModels)},
		{[]string{"w"}, "Choose a worktree", selectRow(summaryActionWorktree)},
		{[]string{"p"}, "Choose a project", selectRow(summaryActionProject)},
		{[]string{"d"}, "Open the gateway dashboard", perform(summaryActionDashboard)},
		{[]string{"r"}, "Open these docs", perform(summaryActionDocs)},
		{[]string{"i"}, "Report an issue", perform(summaryActionIssues)},
		{[]string{"s"}, "Star the repository", perform(summaryActionRepo)},
		{[]string{"y"}, "Install an available update", nil},
		{[]string{"x"}, "Quit & Save", perform(summaryActionQuitSave)},
		{[]string{"q", "esc"}, "Highlight Quit & Discard; press again to quit without saving", highlightThenRun(summaryActionQuitDiscard)},
	}
}

// perform runs action wherever the highlight is.
func perform(action summaryAction) func(chooserModel) (chooserModel, tea.Cmd) {
	return func(m chooserModel) (chooserModel, tea.Cmd) {
		return m.performSummaryAction(action)
	}
}

// highlight moves to the row of action without running it.
func highlight(action summaryAction) func(chooserModel) (chooserModel, tea.Cmd) {
	return func(m chooserModel) (chooserModel, tea.Cmd) {
		m.summaryIdx = m.summaryIndexForAction(action)
		return m, nil
	}
}

// highlightThenRun moves to the row of action, or runs it when already there.
func highlightThenRun(action summaryAction) func(chooserModel) (chooserModel, tea.Cmd) {
	return func(m chooserModel) (chooserModel, tea.Cmd) {
		if m.currentSummaryAction() == action {
			return m.performSummaryAction(action)
		}
		return highlight(action)(m)
	}
}

// selectRow highlights the row of action and runs it, if the screen has that row.
func selectRow(action summaryAction) func(chooserModel) (chooserModel, tea.Cmd) {
	return func(m chooserModel) (chooserModel, tea.Cmd) {
		if !slices.Contains(m.summaryActions(), action) {
			return m, nil
		}
		m, _ = highlight(action)(m)
		return m.performSummaryAction(action)
	}
}
