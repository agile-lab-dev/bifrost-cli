// Package logo renders the logo.
package logo

import (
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

// Render returns the logo for the given terminal width, in the Agile Lab
// colours.
func Render(width int) string {
	if width < inner+2 {
		return compact
	}

	frame := lipgloss.NewStyle().Foreground(BrandColor)
	// row is a line of the box with text, columns wide, in its middle.
	row := func(text string, columns int) string {
		left := (inner - columns) / 2
		return frame.Render("║") + strings.Repeat(" ", left) + text +
			strings.Repeat(" ", inner-columns-left) + frame.Render("║")
	}
	rule := frame.Render("║" + strings.Repeat("═", inner) + "║")

	lines := []string{frame.Render("╔" + strings.Repeat("═", inner) + "╗"), row("", 0)}
	const gap = "   "
	ink := lipgloss.NewStyle().Foreground(inkColor)
	for y, letters := range name {
		top, bottom := mark[2*y], mark[2*y+1]
		lines = append(lines, row(pixelRow(top, bottom)+gap+ink.Render(letters),
			len(top)+len(gap)+utf8.RuneCountInString(letters)))
	}
	tagline := "CLI  ·  by agilelab"
	styled := frame.Render("CLI  ·  by ") + ink.Render("agile") + frame.Render("lab")
	lines = append(lines, row("", 0), rule,
		row(styled, utf8.RuneCountInString(tagline)), rule,
		row(frame.Render(url), len(url)),
		frame.Render("╚"+strings.Repeat("═", inner)+"╝"))
	return strings.Join(lines, "\n")
}

// pixelRow draws two rows of pixels as one line of half blocks.
func pixelRow(top, bottom string) string {
	colors := map[byte]lipgloss.TerminalColor{'d': BrandColor, 'r': ringColor}
	var line strings.Builder
	for x := range len(top) {
		upper, lower := colors[top[x]], colors[bottom[x]]
		style := lipgloss.NewStyle()
		switch {
		case upper == nil && lower == nil:
			line.WriteString(" ")
		case upper == nil:
			line.WriteString(style.Foreground(lower).Render("▄"))
		case lower == nil:
			line.WriteString(style.Foreground(upper).Render("▀"))
		case upper == lower:
			line.WriteString(style.Foreground(upper).Render("█"))
		default:
			line.WriteString(style.Foreground(upper).Background(lower).Render("▀"))
		}
	}
	return line.String()
}
