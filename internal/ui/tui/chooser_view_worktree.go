package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// viewWorktreeList renders the Worktree list: every worktree git knows, plus
// the way to a new one.
func (m chooserModel) viewWorktreeList(body *strings.Builder, st chooserStyles, w int) (title, footer string) {
	body.WriteString("\n")
	if len(m.worktrees) == 0 {
		body.WriteString(st.hint.Render("no worktrees"))
	}
	for i, item := range m.worktrees {
		cursor, style := "  ", st.label
		if i == m.worktreeIdx {
			cursor, style = st.accent.Render("> "), lipgloss.NewStyle().Bold(true)
		}
		current := ""
		if item.Current {
			current = st.hint.Render(" (main checkout)")
		}
		fmt.Fprintf(body, "%s%s%s  %s\n", cursor, style.Render(item.Name), current, st.hint.Render(item.Path))
	}
	body.WriteString("\n" + st.hint.Render("n: new worktree") + "\n")
	name, leaving := m.popUpOrTitle(body, st, w, "Worktrees")
	return name, st.hint.Render("up/down: move  enter: select  n: new  esc: " + leaving)
}

// viewWorktreeName renders the Name screen: the new branch's name.
func (m chooserModel) viewWorktreeName(body *strings.Builder, st chooserStyles, w int) (title, footer string) {
	body.WriteString(m.worktreeNameInput.View())
	name, leaving := m.popUpOrTitle(body, st, w, "New worktree")
	return name, st.hint.Render("type: name  enter: continue  esc: " + leaving)
}

// viewWorktreeBase renders the Base screen: the branches the new worktree can
// branch from, the default first.
func (m chooserModel) viewWorktreeBase(body *strings.Builder, st chooserStyles) (title, footer string) {
	if name := strings.TrimSpace(m.worktreeNameInput.Value()); name != "" {
		body.WriteString(st.hint.Render("name: "+name) + "\n\n")
	}
	if len(m.worktreeBases) == 0 {
		body.WriteString(st.hint.Render("no base branch"))
	}
	for i, base := range m.worktreeBases {
		cursor, style := "  ", st.label
		if i == m.worktreeBaseIdx {
			cursor, style = st.accent.Render("> "), lipgloss.NewStyle().Bold(true)
		}
		fmt.Fprintf(body, "%s%s\n", cursor, style.Render(base))
	}
	name := st.accent.Render("Base branch")
	return name, st.hint.Render("up/down: move  enter: create  esc: back")
}
