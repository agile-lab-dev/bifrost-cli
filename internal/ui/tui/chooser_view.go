package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/maximhq/bifrost/cli/internal/ui/logo"
)

// chooserStyles are the text styles the chooser shares between phases.
type chooserStyles struct {
	hint, label, errorStyle, warnStyle, accent, brand, blocked lipgloss.Style
	success, button, buttonPending                             lipgloss.Style
}

// headingStyle is the style of popup and section titles.
func headingStyle() lipgloss.Style {
	return lipgloss.NewStyle().Bold(true).Foreground(logo.BrandColor)
}

// cursorMark is the disc before the highlighted row of a screen or list.
func cursorMark() string { return lipgloss.NewStyle().Foreground(logo.InkColor).Render("●") + " " }

// listCursor is the marker and the text style of a list row.
func listCursor(st chooserStyles, selected bool) (string, lipgloss.Style) {
	if selected {
		return cursorMark(), lipgloss.NewStyle().Bold(true)
	}
	return "  ", st.label
}

// newChooserStyles returns the colours of the chooser.
func newChooserStyles() chooserStyles {
	return chooserStyles{
		hint:       lipgloss.NewStyle().Foreground(lipgloss.Color("241")),
		label:      lipgloss.NewStyle().Foreground(lipgloss.Color("241")),
		errorStyle: lipgloss.NewStyle().Foreground(lipgloss.Color("196")),
		warnStyle:  lipgloss.NewStyle().Foreground(lipgloss.Color("208")),
		accent:     lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("28")),
		brand:      lipgloss.NewStyle().Foreground(logo.BrandColor),
		blocked:    lipgloss.NewStyle().Foreground(lipgloss.Color("238")).Strikethrough(true),
		success:    lipgloss.NewStyle().Foreground(lipgloss.Color("28")),
		button:     lipgloss.NewStyle().Bold(true).Background(logo.BrandColor).Foreground(lipgloss.Color(logo.InkColor.Light)),

		buttonPending: lipgloss.NewStyle().Background(lipgloss.Color("238")).Foreground(lipgloss.Color("250")),
	}
}

// View implements tea.Model. It renders the current phase of the chooser TUI.
func (m chooserModel) View() string {
	st := newChooserStyles()

	w := m.screenWidth()

	// Build the phase content as a centered title, the notices and a left-aligned body
	var noticeText, body strings.Builder
	noticeWidth := w
	if m.onReady() {
		noticeWidth = m.panelWidth()
	}
	m.writeViewNotices(&noticeText, st, noticeWidth)
	notices := noticeText.String()
	switch {
	case m.prompt != promptNone: // a prompt shows none
		notices = ""
	case m.popupOverSummary(): // the popup takes them in with the body
		body.WriteString(notices)
		notices = ""
	}
	title, footer := m.viewPhase(&body, st, w)

	return m.layoutView(title, notices, body.String(), footer, w)
}

// screenWidth is the terminal width, or 80 before it is known.
func (m chooserModel) screenWidth() int {
	if m.width == 0 {
		return 80
	}
	return m.width
}

// onReady reports whether the Ready screen is shown, with nothing over it.
func (m chooserModel) onReady() bool { return m.phase == phaseSummary && m.prompt == promptNone }

// popupOverSummary reports whether the phase is a popup over the Ready screen.
func (m chooserModel) popupOverSummary() bool {
	return m.phase == phaseClaudeModels || m.returnTo != phaseNone
}

// renderWrapped renders text, wrapped if it is wider than width columns.
func renderWrapped(style lipgloss.Style, text string, width int) string {
	if lipgloss.Width(text) > width {
		style = style.Width(width) // the renderer cuts longer lines
	}
	return style.Render(text)
}

// writeViewNotices writes what goes above the content of every phase.
func (m chooserModel) writeViewNotices(body *strings.Builder, st chooserStyles, w int) {
	if m.message != "" {
		body.WriteString(renderWrapped(st.hint, m.message, w))
		body.WriteString("\n\n")
	}
	if m.failure != "" {
		body.WriteString(renderWrapped(st.errorStyle, m.failure, w))
		body.WriteString("\n\n")
	}
	if m.urlRejected && strings.TrimSpace(m.baseInput.Value()) == "" {
		body.WriteString(st.hint.Render("base URL is required"))
		body.WriteString("\n\n")
	}
	if updateVersion := strings.TrimSpace(m.cfg.UpdateVersion); updateVersion != "" {
		offer := st.accent.Render("Update available: ") + st.hint.Render("bifrost "+updateVersion)
		if !m.typing() { // where y is a letter
			offer = wrapItems([]string{offer, st.accent.Render("press y to update now")}, "  ", w)
		}
		body.WriteString(offer + "\n\n")
	}
	if m.loadErr != "" {
		body.WriteString(renderWrapped(st.errorStyle, m.loadErr, w))
		body.WriteString("\n\n")
	}
}

// layoutView places the logo, title, notices, body and footer on a screen w
// columns wide: the logo and content centered vertically, the footer at the
// bottom.
func (m chooserModel) layoutView(title, notices, body, footer string, w int) string {
	if m.plainLayout {
		return renderPlainChooserView(title, notices+body, footer)
	}
	h := m.height
	if h == 0 {
		h = 24
	}
	left := m.panelLeft()

	header := ""
	if !m.popupOverSummary() {
		version := fmt.Sprintf("%s (%s)", m.cfg.Version, m.cfg.Commit)
		header = indent(logo.Render(m.panelWidth(), version), left+gutter) + "\n\n"
	}

	notices = strings.TrimRight(notices, "\n")
	var content strings.Builder
	if m.onReady() {
		// At a fixed place, so that no value moves the screen as it changes.
		if notices != "" {
			content.WriteString(indent(notices, left+gutter) + "\n\n")
		}
		content.WriteString(indent(strings.TrimRight(body, "\n"), left))
	} else {
		align := centerBlockLeft
		switch m.phase {
		case phaseBaseURL, phaseVirtualKey, phaseModel:
			align = centerBlock
		}
		if title != "" {
			content.WriteString(centerLine(title, w) + "\n\n")
		}
		// Notices are aligned on their own, so a wide one does not move the body.
		if notices != "" {
			content.WriteString(align(notices, w) + "\n\n")
		}
		content.WriteString(align(body, w))
	}

	switch {
	case lipgloss.Width(footer) > w:
		footer = wrapFooter(footer, w)
	case m.onReady():
		footer = indent(footer, min(left+gutter, w-lipgloss.Width(footer)))
	default:
		footer = centerLine(footer, w)
	}

	main := header + content.String()
	free := h - lipgloss.Height(main) - lipgloss.Height(footer)
	if free < 1 {
		main = dropBlankLines(main, 1-free)
		free = max(1, h-lipgloss.Height(main)-lipgloss.Height(footer))
	}
	topPad := free / 2
	// N newlines between two text blocks produce N-1 visible blank lines.
	return strings.Repeat("\n", topPad) + main + strings.Repeat("\n", free-topPad+1) + footer
}

func renderPlainChooserView(title, body, footer string) string {
	var out strings.Builder

	out.WriteString("BIFROST CLI\n\n")
	if title != "" {
		out.WriteString(title)
		out.WriteString("\n\n")
	}

	trimmedBody := strings.TrimRight(body, "\n")
	if trimmedBody != "" {
		out.WriteString(trimmedBody)
		out.WriteString("\n")
	}

	if footer != "" {
		out.WriteString("\n")
		out.WriteString(strings.TrimSpace(footer))
	}

	return out.String()
}

// popupWidth is the width of the popup box on a screen width columns wide.
func popupWidth(width int) int {
	const full = 84
	if width > 0 && width < full+8 {
		// At least 36 columns where the box and its border fit; narrower panes
		// clamp instead of overflowing.
		return max(width-8, min(36, width-2), 1)
	}
	return full
}

// renderChooserPopup wraps chooser content in a bordered box so summary actions
// can open as overlays instead of visually replacing the Ready screen.
func renderChooserPopup(title, content string, width int) string {
	boxWidth := popupWidth(width)
	box := lipgloss.NewStyle().
		Width(boxWidth).
		Padding(0, 1).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("240"))

	var b strings.Builder
	b.WriteString(headingStyle().Render(title))
	b.WriteString("\n")
	b.WriteString(strings.TrimRight(content, "\n"))
	return box.Render(b.String())
}
