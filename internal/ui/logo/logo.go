// Package logo renders the logo and boot header.
package logo

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// BrandColor is the Agile Lab teal.
const BrandColor = lipgloss.Color("#02a4bd")

const compact = "BIFROST CLI"

// Render returns the ASCII logo for the given terminal width.
func Render(width int) string {
	if width < 61 {
		return compact
	}

	return strings.Join([]string{
		"╔═══════════════════════════════════════════════════════════╗",
		"║                                                           ║",
		"║   ██████╗ ██╗███████╗██████╗  ██████╗ ███████╗████████╗   ║",
		"║   ██╔══██╗██║██╔════╝██╔══██╗██╔═══██╗██╔════╝╚══██╔══╝   ║",
		"║   ██████╔╝██║█████╗  ██████╔╝██║   ██║███████╗   ██║      ║",
		"║   ██╔══██╗██║██╔══╝  ██╔══██╗██║   ██║╚════██║   ██║      ║",
		"║   ██████╔╝██║██║     ██║  ██║╚██████╔╝███████║   ██║      ║",
		"║   ╚═════╝ ╚═╝╚═╝     ╚═╝  ╚═╝ ╚═════╝ ╚══════╝   ╚═╝      ║",
		"║                                                           ║",
		"║═══════════════════════════════════════════════════════════║",
		"║                    CLI  ·  by Agile Lab                   ║",
		"║═══════════════════════════════════════════════════════════║",
		"║        https://github.com/agile-lab-dev/bifrost-cli       ║",
		"╚═══════════════════════════════════════════════════════════╝",
	}, "\n")
}

// BootHeader builds the full boot header with the ASCII logo and version info.
func BootHeader(width int, version, commit, source string, noColor bool) string {
	if width < 61 {
		meta := fmt.Sprintf("%s (%s)", version, commit)
		return fmt.Sprintf("\n\n%s\n%s", Render(width), meta)
	}

	meta := fmt.Sprintf("%s (%s)  config=%s", version, commit, source)

	var b strings.Builder
	b.WriteString("\n\n")
	art, info := lipgloss.NewStyle(), lipgloss.NewStyle()
	if !noColor {
		art = art.Foreground(BrandColor)
		info = art.Faint(true)
	}
	b.WriteString(art.Render(Render(width)))
	b.WriteString("\n")
	b.WriteString(info.Render(meta))
	b.WriteString("\n")
	return b.String()
}
