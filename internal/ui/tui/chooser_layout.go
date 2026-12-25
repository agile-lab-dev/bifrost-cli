package tui

import (
	"os"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

func prefersPlainChooserLayout() bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv("TERM_PROGRAM")), "Apple_Terminal")
}

func maskVirtualKey(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "no"
	}

	runes := []rune(value)
	if len(runes) <= 3 {
		return strings.Repeat("*", len(runes))
	}
	if len(runes) <= 5 {
		return string(runes[:1]) + strings.Repeat("*", len(runes)-2) + string(runes[len(runes)-1:])
	}

	return string(runes[:2]) + strings.Repeat("*", len(runes)-5) + string(runes[len(runes)-3:])
}

// centerBlock centers each line of a multi-line string within the given width.
func centerBlock(block string, width int) string {
	lines := strings.Split(block, "\n")
	for i, line := range lines {
		lines[i] = centerLine(line, width)
	}
	return strings.Join(lines, "\n")
}

// centerBlockLeft centers a multi-line block as a whole: it finds the widest
// line, calculates padding to center that width, then applies the same padding
// to every line so the block stays left-aligned internally.
func centerBlockLeft(block string, width int) string {
	lines := strings.Split(block, "\n")
	maxW := 0
	for _, line := range lines {
		if vw := lipgloss.Width(line); vw > maxW {
			maxW = vw
		}
	}
	if maxW >= width {
		return block
	}
	pad := strings.Repeat(" ", (width-maxW)/2)
	for i, line := range lines {
		lines[i] = pad + line
	}
	return strings.Join(lines, "\n")
}

// centerLine pads a single line with leading spaces to center it within width.
func centerLine(line string, width int) string {
	visible := lipgloss.Width(line)
	if visible >= width {
		return line
	}
	pad := (width - visible) / 2
	return strings.Repeat(" ", pad) + line
}

// wrapFooter splits a footer string into multiple centered lines so it fits
// within the given width. It splits at double-space boundaries between items.
func wrapFooter(footer string, width int) string {
	// Split on double-space which separates footer items
	parts := strings.Split(footer, "  ")
	var lines []string
	current := ""
	for _, p := range parts {
		candidate := current
		if candidate != "" {
			candidate += "  "
		}
		candidate += p
		if lipgloss.Width(candidate) > width && current != "" {
			lines = append(lines, centerLine(strings.TrimSpace(current), width))
			current = p
		} else {
			current = candidate
		}
	}
	if strings.TrimSpace(current) != "" {
		lines = append(lines, centerLine(strings.TrimSpace(current), width))
	}
	return strings.Join(lines, "\n")
}
