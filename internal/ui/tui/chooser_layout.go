package tui

import (
	"os"
	"slices"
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

// indent moves every line of block n columns to the right.
func indent(block string, n int) string {
	pad := strings.Repeat(" ", n)
	return pad + strings.ReplaceAll(block, "\n", "\n"+pad)
}

// dropBlankLines removes up to n blank lines, the lowest first.
func dropBlankLines(block string, n int) string {
	lines := strings.Split(block, "\n")
	for i := len(lines) - 1; i >= 0 && n > 0; i-- {
		if strings.TrimSpace(lines[i]) == "" {
			lines = slices.Delete(lines, i, i+1)
			n--
		}
	}
	return strings.Join(lines, "\n")
}

// wrapItems joins items with separator, and breaks the line before one that
// would pass width.
func wrapItems(items []string, separator string, width int) string {
	lines := []string{items[0]}
	for _, item := range items[1:] {
		last := &lines[len(lines)-1]
		if lipgloss.Width(*last+separator+item) > width {
			lines = append(lines, item)
			continue
		}
		*last += separator + item
	}
	return strings.Join(lines, "\n")
}

// homeAsTilde shortens a path in the user's home directory.
func homeAsTilde(path string) string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return path
	}
	if rest, found := strings.CutPrefix(path, home+string(os.PathSeparator)); found {
		return "~" + string(os.PathSeparator) + rest
	}
	return path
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
	return indent(block, max(0, (width-lipgloss.Width(block))/2))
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
