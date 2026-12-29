package tui

import (
	"cmp"
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// maxListRows is the most rows a chooser list shows; the rest scrolls.
const maxListRows = 10

// listRows is how many rows fit under above, the content written so far.
func (m chooserModel) listRows(above string, w int) int {
	// Title and gap, popup border and heading, the two scroll hints, the gap
	// above the footer and a footer of up to two lines.
	const around = 10
	height := cmp.Or(m.height, 24)
	used := lipgloss.Height(lipgloss.NewStyle().Width(popupWidth(w) - 2).Render(above))
	return max(1, min(maxListRows, height-used-around))
}

// listCursor is the marker and the text style of a list row.
func listCursor(st chooserStyles, selected bool) (string, lipgloss.Style) {
	if selected {
		return st.accent.Render("> "), lipgloss.NewStyle().Bold(true)
	}
	return "  ", st.label
}

// viewWorktreeList renders the Worktree list: the worktrees the filter shows,
// then a row that creates a worktree of the typed branch.
func (m chooserModel) viewWorktreeList(body *strings.Builder, st chooserStyles, w int) (title, footer string) {
	body.WriteString("\n")
	body.WriteString(st.hint.Render("filter: "+m.worktreeFilter.View()) + "\n")
	matches, total := m.worktreeMatches(), m.worktreeRows()
	if len(matches) == 0 && m.worktreeFilter.Value() != "" {
		body.WriteString("\n" + st.accent.Render("no worktree matches \""+m.worktreeFilter.Value()+"\"") + "\n")
	}
	row := lipgloss.NewStyle().MaxWidth(popupWidth(w) - 2) // one line a row
	writeScrolled(body, st.hint, m.worktreeIdx, total, m.listRows(body.String(), w), func(i int) string {
		cursor, style := listCursor(st, i == m.worktreeIdx)
		if i == len(matches) {
			create := fmt.Sprintf("+ create a worktree on branch %q", m.createName())
			return row.Render(cursor + style.Render(create))
		}
		item := matches[i]
		current := ""
		if item.Main {
			current = st.hint.Render(" (main checkout)")
		}
		path := item.Path
		if item.Pending {
			path = "(created at start)"
		}
		return row.Render(fmt.Sprintf("%s%s%s  %s", cursor, style.Render(item.Name), current, st.hint.Render(path)))
	})
	name, _ := m.popUpOrTitle(body, st, w, "Worktrees")
	return name, st.hint.Render("type: filter  enter: select  del: delete  esc: clear or back")
}

// viewWorktreeName renders the Name screen: the branch of the new worktree.
func (m chooserModel) viewWorktreeName(body *strings.Builder, st chooserStyles, w int) (title, footer string) {
	body.WriteString(m.worktreeNameInput.View())
	name, _ := m.popUpOrTitle(body, st, w, "New branch")
	return name, st.hint.Render("type: branch name  enter: select  esc: back")
}

// viewWorktreeBase renders the Base screen: the branches the new worktree can
// branch from, the default first, filtered by what the user types.
func (m chooserModel) viewWorktreeBase(body *strings.Builder, st chooserStyles, w int) (title, footer string) {
	if name := strings.TrimSpace(m.worktreeNameInput.Value()); name != "" {
		body.WriteString(st.hint.Render("name: "+name) + "\n\n")
	}
	body.WriteString(st.hint.Render("filter: "+m.worktreeBaseFilter.View()) + "\n")
	matches := m.baseMatches()
	if len(matches) == 0 {
		body.WriteString(st.hint.Render("no matching branch"))
	}
	writeScrolled(body, st.hint, m.worktreeBaseIdx, len(matches), m.listRows(body.String(), w), func(i int) string {
		cursor, style := listCursor(st, i == m.worktreeBaseIdx)
		return lipgloss.NewStyle().MaxWidth(w).Render(cursor + style.Render(matches[i]))
	})
	name := st.accent.Render("Base branch")
	return name, st.hint.Render("type: filter  up/down: move  enter: select  esc: clear or back")
}
