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
}

// headingStyle is the style of popup and section titles.
func headingStyle() lipgloss.Style {
	return lipgloss.NewStyle().Bold(true).Foreground(logo.BrandColor)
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
	}
}

// View implements tea.Model. It renders the current phase of the chooser TUI.
func (m chooserModel) View() string {
	st := newChooserStyles()

	w := m.screenWidth()

	// Build the phase content as a centered title, the notices and a left-aligned body
	var noticeText, body strings.Builder
	m.writeViewNotices(&noticeText, st, w)
	notices := noticeText.String()
	switch {
	case m.prompt != promptNone: // a prompt shows none
		notices = ""
	case m.popupOverSummary(): // the popup takes them in with the body
		body.WriteString(notices)
		notices = ""
	}
	title, footer := m.viewPhase(&body, st, w)

	return m.layoutView(st, title, notices, body.String(), footer, w)
}

// screenWidth is the terminal width, or 80 before it is known.
func (m chooserModel) screenWidth() int {
	if m.width == 0 {
		return 80
	}
	return m.width
}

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
		body.WriteString(st.accent.Render("Update available: "))
		body.WriteString(st.hint.Render("bifrost " + updateVersion))
		if !m.typing() { // where y is a letter
			body.WriteString(st.accent.Render("  press y to update now"))
		}
		body.WriteString("\n\n")
	}
	if m.loadErr != "" {
		body.WriteString(renderWrapped(st.errorStyle, m.loadErr, w))
		body.WriteString("\n\n")
	}
}

// layoutView places the logo, title, notices, body and footer on a screen w
// columns wide.
func (m chooserModel) layoutView(st chooserStyles, title, notices, bodyStr, footer string, w int) string {
	h := m.height
	if h == 0 {
		h = 24
	}

	logoBlock := ""
	if !m.popupOverSummary() {
		logoBlock = logo.Render(w)
	}

	// Meta line
	meta := st.hint.Render(fmt.Sprintf("%s (%s)  config=%s", m.cfg.Version, m.cfg.Commit, m.cfg.ConfigSrc))

	// Compose: vertically center logo+content, footer at bottom
	// Center body: per-line for input phases, block-aligned for harness/summary
	align := centerBlockLeft
	switch m.phase {
	case phaseBaseURL, phaseVirtualKey, phaseModel:
		align = centerBlock
	}

	// Combine title (if any) + body into content
	var content strings.Builder
	if title != "" {
		content.WriteString(centerLine(title, w))
		content.WriteString("\n\n")
	}
	// Notices are aligned on their own, so a wide one does not move the body.
	if notices != "" {
		content.WriteString(align(strings.TrimRight(notices, "\n"), w))
		content.WriteString("\n\n")
	}
	content.WriteString(align(bodyStr, w))
	contentStr := content.String()

	if m.plainLayout {
		return renderPlainChooserView(title, notices+bodyStr, footer)
	}

	logoLines := 0
	if logoBlock != "" {
		logoLines = strings.Count(logoBlock, "\n") + 1
	}
	contentLines := strings.Count(contentStr, "\n") + 1

	// Calculate how many lines the footer will occupy after wrapping
	footerLines := 1
	if lipgloss.Width(footer) > w {
		footerLines = strings.Count(wrapFooter(footer, w), "\n") + 1
	}

	bodyHeight := logoLines + contentLines
	if logoBlock != "" {
		bodyHeight += 2 // meta line and blank gap after logo
	}
	topPad := (h - bodyHeight - footerLines) / 2
	if topPad < 0 {
		topPad = 0
	}
	bottomPad := h - topPad - bodyHeight - footerLines
	if bottomPad < 1 {
		bottomPad = 1
	}

	centeredMeta := centerLine(meta, w)

	var out strings.Builder
	if topPad > 0 {
		out.WriteString(strings.Repeat("\n", topPad))
	}
	if logoBlock != "" {
		out.WriteString(centerBlock(logoBlock, w))
		out.WriteString("\n")
		out.WriteString(centeredMeta)
		out.WriteString("\n\n")
	}
	out.WriteString(contentStr)
	// N newlines between two text blocks produce N-1 visible blank lines,
	// so emit bottomPad+1 to get exactly bottomPad blank lines.
	out.WriteString(strings.Repeat("\n", bottomPad+1))
	// Wrap footer into multiple centered lines if it exceeds terminal width
	if lipgloss.Width(footer) > w {
		out.WriteString(wrapFooter(footer, w))
	} else {
		out.WriteString(centerLine(footer, w))
	}

	return out.String()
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
