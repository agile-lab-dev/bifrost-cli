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
	// hinted reports whether the footer lists the key; nil never does.
	hinted func(chooserModel) bool
}

// readyKeys lists the Ready screen's keys in the order of the docs.
func readyKeys() []readyKey {
	always := func(chooserModel) bool { return true }
	return []readyKey{
		{[]string{"enter"}, "Run the selected row", func(m chooserModel) (chooserModel, tea.Cmd) {
			return m.performSummaryAction(m.currentSummaryAction())
		}, nil},
		{[]string{"u"}, "Edit the gateway URL", selectRow(summaryActionBaseURL), always},
		{[]string{"v"}, "Edit the virtual key", selectRow(summaryActionVirtualKey), always},
		{[]string{"a"}, "Enterprise SSO sign-in or sign-out, when the gateway offers it", perform(summaryActionEnterpriseSSO), chooserModel.enterpriseSSOVisible},
		{[]string{"h"}, "Change the coding agent", perform(summaryActionHarness), whenEnabled(summaryActionHarness)},
		{[]string{"m"}, "Change the model", perform(summaryActionModel), whenEnabled(summaryActionModel)},
		{[]string{"c"}, "Claude Code models per role", selectRow(summaryActionClaudeModels), whenEnabled(summaryActionClaudeModels)},
		{[]string{"w"}, "Set a worktree, when the agent supports it", perform(summaryActionWorktree), whenEnabled(summaryActionWorktree)},
		{[]string{"d"}, "Open the gateway dashboard", perform(summaryActionDashboard), always},
		{[]string{"r"}, "Open these docs", perform(summaryActionDocs), always},
		{[]string{"i"}, "Report an issue", perform(summaryActionIssues), always},
		{[]string{"s"}, "Star the repository", perform(summaryActionRepo), always},
		{[]string{"y"}, "Install an available update", nil, nil},
		{[]string{"x"}, "Quit & Save", perform(summaryActionQuitSave), always},
		{[]string{"q", "esc"}, "Highlight Quit & Discard", highlight(summaryActionQuitDiscard), always},
	}
}

// whenEnabled hints a key while the screen shows the row of action, enabled.
func whenEnabled(action summaryAction) func(chooserModel) bool {
	return func(m chooserModel) bool { return m.enabled(action) }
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
