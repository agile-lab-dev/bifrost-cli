// Package logo renders the logo and boot header.
package logo

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/lipgloss"
)

// BrandColor is the Agile Lab teal.
const BrandColor = lipgloss.Color("#02a4bd")

const (
	ringColor = lipgloss.Color("#3f7f90")
	compact   = "BIFROST CLI"
	url       = "https://github.com/agile-lab-dev/bifrost-cli"
	// inner is the width of the banner between its two borders.
	inner = 59
)

// inkColor is the Agile Lab navy, or white where navy would not show.
var inkColor = lipgloss.AdaptiveColor{Light: "#0e1f53", Dark: "#ffffff"}

// mark draws the Agile Lab mark in pixels, two rows per line of text:
// d is the disc and r the ring.
var mark = [...]string{
	"  ddd  rrrr  ",
	" dddd rrrrrr ",
	"dddd rr    rr",
	"dddd rr    rr",
	"dddd rr    rr",
	"dddd rr    rr",
	" dddd rrrrrr ",
	"  ddd  rrrr  ",
}

// name spells BIFROST beside the mark, one string per line of text.
var name = [len(mark) / 2]string{
	"▛▀▖▜▘▛▀▘▛▀▖▞▀▖▞▀▖▀▛▘",
	"▙▄▘▐ ▙▄ ▙▄▘▌ ▌▚▄  ▌ ",
	"▌ ▌▐ ▌  ▌▚ ▌ ▌▖ ▌ ▌ ",
	"▀▀ ▀▘▘  ▘ ▘▝▀ ▝▀  ▘ ",
}

// painter colours a piece of the logo.
type painter func(style lipgloss.Style, text string) string

// Render returns the logo for the given terminal width, in the Agile Lab colours
// when color is true.
func Render(width int, color bool) string {
	if width < inner+2 {
		return compact
	}

	paint := painter(func(style lipgloss.Style, text string) string {
		if !color {
			return text
		}
		return style.Render(text)
	})
	frame := lipgloss.NewStyle().Foreground(BrandColor)
	// row is a line of the box with text, columns wide, in its middle.
	row := func(text string, columns int) string {
		left := (inner - columns) / 2
		return paint(frame, "║") + strings.Repeat(" ", left) + text +
			strings.Repeat(" ", inner-columns-left) + paint(frame, "║")
	}
	rule := paint(frame, "║"+strings.Repeat("═", inner)+"║")

	lines := []string{paint(frame, "╔"+strings.Repeat("═", inner)+"╗"), row("", 0)}
	const gap = "   "
	ink := lipgloss.NewStyle().Foreground(inkColor)
	for y, letters := range name {
		top, bottom := mark[2*y], mark[2*y+1]
		lines = append(lines, row(paint.pixelRow(top, bottom)+gap+paint(ink, letters),
			len(top)+len(gap)+utf8.RuneCountInString(letters)))
	}
	tagline := "CLI  ·  by agilelab"
	styled := paint(frame, "CLI  ·  by ") + paint(ink, "agile") + paint(frame, "lab")
	lines = append(lines, row("", 0), rule,
		row(styled, utf8.RuneCountInString(tagline)), rule,
		row(paint(frame, url), len(url)),
		paint(frame, "╚"+strings.Repeat("═", inner)+"╝"))
	return strings.Join(lines, "\n")
}

// pixelRow draws two rows of pixels as one line of half blocks.
func (paint painter) pixelRow(top, bottom string) string {
	colors := map[byte]lipgloss.TerminalColor{'d': BrandColor, 'r': ringColor}
	var line strings.Builder
	for x := range len(top) {
		upper, lower := colors[top[x]], colors[bottom[x]]
		style := lipgloss.NewStyle()
		switch {
		case upper == nil && lower == nil:
			line.WriteString(" ")
		case upper == nil:
			line.WriteString(paint(style.Foreground(lower), "▄"))
		case lower == nil:
			line.WriteString(paint(style.Foreground(upper), "▀"))
		case upper == lower:
			line.WriteString(paint(style.Foreground(upper), "█"))
		default:
			line.WriteString(paint(style.Foreground(upper).Background(lower), "▀"))
		}
	}
	return line.String()
}

// BootHeader builds the full boot header with the ASCII logo and version info.
func BootHeader(width int, version, commit, source string, noColor bool) string {
	if width < 61 {
		meta := fmt.Sprintf("%s (%s)", version, commit)
		return fmt.Sprintf("\n\n%s\n%s", compact, meta)
	}

	meta := fmt.Sprintf("%s (%s)  config=%s", version, commit, source)

	var b strings.Builder
	b.WriteString("\n\n")
	info := lipgloss.NewStyle()
	if !noColor {
		info = info.Foreground(BrandColor).Faint(true)
	}
	b.WriteString(Render(width, !noColor))
	b.WriteString("\n")
	b.WriteString(info.Render(meta))
	b.WriteString("\n")
	return b.String()
}
