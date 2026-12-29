package tui

import (
	"slices"

	tea "github.com/charmbracelet/bubbletea"
)

// askRemoveWorktree asks before deleting the highlighted worktree. The create
// row is not a worktree; a pending one is not on disk yet; and Bifrost cannot
// run without the directory it was started in.
func (m chooserModel) askRemoveWorktree() chooserModel {
	list := m.worktreeMatches()
	if m.worktreeIdx >= len(list) {
		return m
	}
	m.message, m.failure = "", ""
	switch item := list[m.worktreeIdx]; {
	case item.Main:
		m.message = "cannot delete the main checkout"
	case item.Current:
		m.message = "cannot delete the checkout Bifrost runs in"
	case item.Pending:
		m.message = "this worktree is not created yet"
	default:
		m.removing = item
		return m.ask(promptRemoveWorktree)
	}
	return m
}

// removeWorktreeText is the delete prompt's question. Git removes ignored
// files without asking, so the prompt says so.
func (m chooserModel) removeWorktreeText() string {
	text := "Delete " + m.removing.Path + "?\n\nIts ignored files are deleted too."
	if m.removing.Name == "" {
		return text + " Its HEAD is detached: commits on no branch may be lost."
	}
	return text + " The branch " + m.removing.Name + " is kept."
}

// removeWorktree asks the flow to delete the confirmed worktree. Keys wait for
// the answer.
func (m chooserModel) removeWorktree() (chooserModel, tea.Cmd) {
	m.checking = true
	return m, m.commands.worktrees(WorktreeRequest{Action: WorktreeRemove, Name: m.removing.Name, Path: m.removing.Path})
}

// applyRemoval shows the worktrees left and why git failed, if it did, and
// forgets the chosen worktree when it is gone.
func (m chooserModel) applyRemoval(msg worktreesMsg) (chooserModel, tea.Cmd) {
	m.checking = false
	if msg.err != nil {
		m.failure = msg.err.Error()
	}
	if msg.listErr != nil {
		m.failure = msg.listErr.Error()
		return m, nil
	}
	gone := !slices.ContainsFunc(msg.list, func(o WorktreeOption) bool { return o.Path == msg.request.Path })
	if name := msg.request.Name; gone && name != "" && name == m.chosen.Worktree {
		m.chosen.Worktree, m.chosen.WorktreeBase = "", ""
	}
	return m.showWorktrees(msg.list), nil
}
