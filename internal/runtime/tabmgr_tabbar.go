//go:build !windows

package runtime

import (
	"fmt"
	"os"
	"strings"
	"time"
)

// ─────────────────────────────────────────────────────────────────────────────
// Tab bar rendering
// ─────────────────────────────────────────────────────────────────────────────

// buildTabBarString returns the styled tab bar content (one row of ANSI-styled
// text) without any cursor positioning. Used by both renderFrame and drawTabBar.
// tabStatusEmoji returns a status indicator emoji for the given tab.
// Priority: ⏳ startup > 🔔 notification > 🧠 progress > ✅ idle/ready.
// The tab's VT lock must NOT be held by the caller.
func tabStatusEmoji(tab *Tab) string {
	now := time.Now()

	if tab.exited.Load() || tab.vt == nil {
		return ""
	}
	if !tab.startedAt.IsZero() && now.Sub(tab.startedAt) < tabStartingWindow {
		return "⏳"
	}
	tab.statusMu.RLock()
	bell := tab.bell
	tab.statusMu.RUnlock()
	if bell {
		return "🔔"
	}
	if tabHasRecentScreenProgress(tab, now) && !tabHasRecentUserInput(tab, now) {
		return "🧠"
	}
	return "✅"
}

func (tm *TabManager) buildTabBarString() string {
	tm.mu.Lock()
	tabs := make([]*Tab, len(tm.tabs))
	copy(tabs, tm.tabs)
	active := tm.activeIdx
	cols := int(tm.cols)
	cmdMode := tm.commandMode
	quitConfirm := tm.quitConfirm
	scrollMode := tm.scrollMode
	scrollOffset := tm.scrollOffset
	noticeText := tm.noticeText
	noticeLevel := tm.noticeLevel
	tm.mu.Unlock()

	var b strings.Builder

	// Background color: blue in command mode, dark gray normally.
	bg := "\x1b[48;5;236m"
	if cmdMode {
		bg = "\x1b[48;5;22m"
	}
	if noticeText != "" && noticeLevel == TabNoticeError {
		bg = "\x1b[48;5;88m"
	}
	reset := "\x1b[0m"
	versionLabel := ""
	if tm.version != "" && noticeText == "" {
		versionLabel = " " + normalizedVersionLabel(tm.version) + " "
	}

	b.WriteString("\x1b[2K")
	b.WriteString(bg)
	b.WriteString(tabBarBrandString(bg))

	if len(tabs) == 0 {
		activeBg := "\x1b[0;48;5;238;1;37m"
		if cmdMode {
			activeBg = "\x1b[0;48;5;28;1;37m"
		}
		b.WriteString(activeBg + " Home ")
	} else {
		for i, tab := range tabs {
			status := tabStatusEmoji(tab)
			var label string
			if status != "" {
				label = fmt.Sprintf(" %s %d:%s ", status, i+1, tab.label)
			} else {
				label = fmt.Sprintf(" %d:%s ", i+1, tab.label)
			}
			if i == active {
				activeBg := "\x1b[0;48;5;238;1;37m"
				if cmdMode {
					activeBg = "\x1b[0;48;5;28;1;37m"
				}
				b.WriteString(activeBg)
			} else if tab.exited.Load() {
				b.WriteString(bg + "\x1b[2;37m")
			} else {
				b.WriteString(bg + "\x1b[37m")
			}
			b.WriteString(label)
		}
	}

	hint := " " + tabModeHintLabel() + " tab mode "
	if noticeText != "" {
		if noticeLevel == TabNoticeError {
			hint = " error: " + noticeText + "  Esc: clear "
		} else {
			hint = " " + noticeText + " "
		}
	} else if quitConfirm {
		hint = " Quit Bifrost?  Ctrl+C: confirm  Esc: cancel "
	} else if scrollMode {
		sbLen := 0
		if active < len(tabs) && tabs[active] != nil && tabs[active].sb != nil {
			sbLen = tabs[active].sb.length()
		}
		hint = fmt.Sprintf(" SCROLL -%d/%d  j/k PgUp/PgDn g  q:exit ", scrollOffset, sbLen)
	} else if cmdMode {
		hint = " n:new e:edit session x:close h/l:move 1-9:jump [:scroll"
		if tm.updateVersion != "" {
			hint += " u:update"
		}
		hint += " Esc:resume "
	}
	contentWidth := tm.tabBarContentWidth(tabs)
	availableHint := cols - contentWidth - len(versionLabel)
	if availableHint < 0 {
		availableHint = 0
	}
	hint = truncateCells(hint, availableHint)
	used := contentWidth + len(hint) + len(versionLabel)
	if cols > used {
		b.WriteString(bg + strings.Repeat(" ", cols-used))
	}
	b.WriteString(bg + "\x1b[2m" + hint)
	if versionLabel != "" {
		b.WriteString(bg + "\x1b[36m" + versionLabel)
	}
	b.WriteString(reset)
	return b.String()
}

// drawTabBar renders the tab bar on the last terminal row as a standalone
// operation (with cursor save/restore). Used during the chooser flow and
// initial startup before the render loop takes over.
func (tm *TabManager) drawTabBar() {
	tm.mu.Lock()
	rows := tm.rows
	tm.mu.Unlock()

	content := tm.buildTabBarString()

	var b strings.Builder
	b.WriteString(tm.syncHostInputModes(0))
	b.WriteString("\x1b[r")   // reset scroll region before absolute positioning
	b.WriteString("\x1b[?6l") // absolute origin mode
	b.WriteString("\x1b[s")
	fmt.Fprintf(&b, "\x1b[%d;1H", rows)
	b.WriteString(content)
	b.WriteString("\x1b[u")

	tm.writeString(b.String())
}

func (tm *TabManager) tabBarContentWidth(tabs []*Tab) int {
	used := tabBarBrandWidth()
	if len(tabs) == 0 {
		return used + len(" Home ")
	}
	for i, tab := range tabs {
		status := tabStatusEmoji(tab)
		if status != "" {
			used += 4 // emoji (2 cells) + space + space
		}
		used += len(fmt.Sprintf(" %d:%s ", i+1, tab.label))
	}
	return used
}

func tabBarTabIndexAtColumn(tabs []*Tab, col int) int {
	if len(tabs) == 0 || col <= tabBarBrandWidth() {
		return -1
	}

	pos := tabBarBrandWidth() + 1
	for i, tab := range tabs {
		width := len(fmt.Sprintf(" %d:%s ", i+1, tab.label))
		if status := tabStatusEmoji(tab); status != "" {
			width += 4
		}
		if col >= pos && col < pos+width {
			return i
		}
		pos += width
	}

	return -1
}

func tabBarBrandString(bg string) string {
	var b strings.Builder
	b.WriteString(bg)
	b.WriteString(" ")
	b.WriteString("\x1b[1;36mBifrost CLI ")
	return b.String()
}

func tabBarBrandWidth() int {
	return 1 + len("Bifrost CLI ")
}

func normalizedVersionLabel(version string) string {
	version = strings.TrimSpace(version)
	if version == "" {
		return ""
	}
	if strings.HasPrefix(version, "v") {
		return version
	}
	return "v" + version
}

// tabModeHintLabel returns the tab-mode shortcut shown in the bottom bar.
// Inside tmux, Ctrl+B is normally tmux's own prefix, so Bifrost advertises
// Ctrl+G as the one-press shortcut.
func tabModeHintLabel() string {
	if strings.TrimSpace(os.Getenv("TMUX")) != "" {
		return "^G"
	}
	return "^B"
}

// truncateCells trims a plain ASCII status string to fit in the requested cell
// width. It is used only for tab-bar hints, which intentionally avoid ANSI.
func truncateCells(value string, maxCells int) string {
	if maxCells <= 0 {
		return ""
	}
	if len(value) <= maxCells {
		return value
	}
	if maxCells <= 1 {
		return value[:maxCells]
	}
	return value[:maxCells-1] + "…"
}
