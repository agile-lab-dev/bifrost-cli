//go:build !windows

package runtime

import (
	"fmt"
	"strings"
)

// renderCommandPopup draws the Ctrl+B tab selector overlay on top of the active
// tab frame. The overlay lists all existing tabs plus a final new-tab action.
func (tm *TabManager) renderCommandPopup(rows, cols int) string {
	tabs, active, selected := tm.commandPopupTabs()
	box := placeCommandPopup(rows, cols, len(tabs))
	top, left, height := box.top, box.left, box.height
	inner := box.width - 2
	start, end := commandPopupTabRange(selected, len(tabs), height)

	var b strings.Builder
	writeAt := func(row int, text string) {
		fmt.Fprintf(&b, "\x1b[%d;%dH%s", row, left, text)
	}
	pad := func(text string) string {
		if len(text) > inner {
			if inner > 1 {
				text = text[:inner-1] + "…"
			} else {
				text = text[:inner]
			}
		}
		if len(text) < inner {
			text += strings.Repeat(" ", inner-len(text))
		}
		return text
	}
	rowText := func(idx int, text string) string {
		prefix := "  "
		if idx == selected {
			prefix = "> "
		}
		return pad(prefix + text)
	}

	topBorder := "┌" + strings.Repeat("─", inner) + "┐"
	bottomBorder := "└" + strings.Repeat("─", inner) + "┘"
	writeAt(top, "\x1b[38;5;240m"+topBorder+"\x1b[0m")
	writeAt(top+1, "\x1b[38;5;240m│\x1b[0m"+pad(" Tabs")+"\x1b[38;5;240m│\x1b[0m")

	row := top + 2
	if start > 0 {
		writeAt(row, "\x1b[38;5;240m│\x1b[0m"+pad(fmt.Sprintf("  ... %d more above", start))+"\x1b[38;5;240m│\x1b[0m")
		row++
	}
	for i := start; i < end && row < top+height-2; i++ {
		label := fmt.Sprintf("%d:%s", i+1, tabs[i].label)
		if i == active {
			label += "  active"
		}
		style := "\x1b[37m"
		if i == selected {
			style = "\x1b[0;48;5;28;1;37m"
		}
		writeAt(row, "\x1b[38;5;240m│\x1b[0m"+style+rowText(i, label)+"\x1b[0m\x1b[38;5;240m│\x1b[0m")
		row++
	}
	if end < len(tabs) && row < top+height-2 {
		writeAt(row, "\x1b[38;5;240m│\x1b[0m"+pad(fmt.Sprintf("  ... %d more below", len(tabs)-end))+"\x1b[38;5;240m│\x1b[0m")
		row++
	}

	if row < top+height-2 {
		writeAt(row, "\x1b[38;5;240m│\x1b[0m"+pad("")+"\x1b[38;5;240m│\x1b[0m")
		row++
	}
	newStyle := "\x1b[37m"
	if selected == len(tabs) {
		newStyle = "\x1b[0;48;5;28;1;37m"
	}
	if row < top+height-1 {
		writeAt(row, "\x1b[38;5;240m│\x1b[0m"+newStyle+rowText(len(tabs), "+ New tab")+"\x1b[0m\x1b[38;5;240m│\x1b[0m")
		row++
	}
	for row < top+height-1 {
		writeAt(row, "\x1b[38;5;240m│\x1b[0m"+pad("")+"\x1b[38;5;240m│\x1b[0m")
		row++
	}
	writeAt(top+height-1, "\x1b[38;5;240m"+bottomBorder+"\x1b[0m")
	return b.String()
}

// commandPopupTabs returns a copy of the tab list, the active tab and the
// popup selection, clamped to a row of the popup.
func (tm *TabManager) commandPopupTabs() (tabs []*Tab, active, selected int) {
	tm.mu.Lock()
	tabs = make([]*Tab, len(tm.tabs))
	copy(tabs, tm.tabs)
	active = tm.activeIdx
	selected = tm.commandIdx
	tm.mu.Unlock()

	if selected < 0 {
		selected = 0
	}
	maxSelection := len(tabs)
	if selected > maxSelection {
		selected = maxSelection
	}
	return tabs, active, selected
}

// popupBox is the position and size of the command popup, in terminal cells.
type popupBox struct {
	top, left, width, height int
}

// placeCommandPopup sizes the popup for tabCount tabs and centres it above the
// tab bar.
func placeCommandPopup(rows, cols, tabCount int) popupBox {
	width := 56
	if cols-4 < width {
		width = cols - 4
	}
	// Only enforce the 28-column minimum when the pane can fit it; otherwise
	// clamp to the available width so the overlay never overflows a tiny pane.
	if cols >= 32 && width < 28 {
		width = 28
	}
	if width < 1 {
		width = 1
	}

	maxTabRows := 9
	if tabCount < maxTabRows {
		maxTabRows = tabCount
	}
	bodyRows := maxTabRows + 1
	height := bodyRows + 4
	contentRows := rows - 1
	if height > contentRows {
		height = contentRows
	}
	if contentRows >= 6 && height < 6 {
		height = 6
	}
	if height < 1 {
		height = 1
	}

	top := (contentRows-height)/2 + 1
	left := (cols-width)/2 + 1
	if top < 1 {
		top = 1
	}
	if left < 1 {
		left = 1
	}
	return popupBox{top: top, left: left, width: width, height: height}
}

// commandPopupTabRange returns the tabs a popup of the given height lists.
func commandPopupTabRange(selected, total, height int) (start, end int) {
	visibleTabs := height - 5
	if visibleTabs < 0 {
		visibleTabs = 0
	}
	if visibleTabs > total {
		visibleTabs = total
	}
	if selected < total && visibleTabs > 0 {
		start, _ = commandPopupScrollWindow(selected, total, visibleTabs)
	}
	end = start + visibleTabs
	if end > total {
		end = total
	}
	return start, end
}

// commandPopupScrollWindow calculates the visible tab range for the command
// popup while keeping the selected tab near the middle of the list.
func commandPopupScrollWindow(cursor, total, maxVisible int) (start, end int) {
	if total <= maxVisible {
		return 0, total
	}
	half := maxVisible / 2
	start = cursor - half
	if start < 0 {
		start = 0
	}
	end = start + maxVisible
	if end > total {
		end = total
		start = end - maxVisible
	}
	return start, end
}
