// Package logo renders the logo.
package logo

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// BrandColor is the Agile Lab teal.
const BrandColor = lipgloss.Color("#02a4bd")

const (
	ringColor = lipgloss.Color("#3f7f90")
	compact   = "BIFROST CLI"
)

// inkColor is the Agile Lab navy, or white where navy would not show.
var inkColor = lipgloss.AdaptiveColor{Light: "#0e1f53", Dark: "#ffffff"}

// Render returns the logo over a rule, width columns wide, in the Agile Lab
// colours. The version is at the right end, unless there is no room for it.
func Render(width int, version string) string {
	teal := lipgloss.NewStyle().Foreground(BrandColor)
	ring := lipgloss.NewStyle().Foreground(ringColor)
	ink := lipgloss.NewStyle().Foreground(inkColor)

	line := teal.Render("◖") + ring.Render("◯") + "  " + ink.Bold(true).Render("BIFROST") +
		teal.Render(" CLI  ·  by ") + ink.UnsetBold().Render("agile") + teal.Render("lab")
	if lipgloss.Width(line) > width {
		return compact
	}
	const gap = 2
	if free := width - lipgloss.Width(line) - lipgloss.Width(version); free >= gap {
		line += strings.Repeat(" ", free) + ring.Render(version)
	}
	return line + "\n" + ring.Render(strings.Repeat("─", width))
}
