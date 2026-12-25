//go:build !windows

package runtime

import (
	"fmt"
	"strings"
	"time"

	"github.com/maximhq/vt10x"
)

// ─────────────────────────────────────────────────────────────────────────────
// Frame-based rendering
// ─────────────────────────────────────────────────────────────────────────────

// renderLoop drives frame rendering at ~30fps. It reads the active tab's VT
// emulator state and composites it with the tab bar into a single atomic frame.
// A slower status tick (~2s) forces redraws so tab status indicators update
// when output stops (e.g. generating → waiting transition).
func (tm *TabManager) renderLoop() {
	frameTicker := time.NewTicker(33 * time.Millisecond)
	statusTicker := time.NewTicker(2 * time.Second)
	defer frameTicker.Stop()
	defer statusTicker.Stop()
	for {
		select {
		case <-frameTicker.C:
			tm.expireNoticeIfNeeded()
			tm.renderFrame()
		case <-statusTicker.C:
			tm.mu.Lock()
			tm.needsRender = true
			tm.mu.Unlock()
		case <-tm.closeCh:
			return
		}
	}
}

// renderFrame composites the active tab's VT screen content with the tab bar
// into a single write, using synchronized output to prevent tearing.
func (tm *TabManager) renderFrame() {
	tm.mu.Lock()
	if !tm.needsRender || tm.paused {
		tm.mu.Unlock()
		return
	}
	tm.needsRender = false
	if tm.activeIdx >= len(tm.tabs) {
		tm.mu.Unlock()
		return
	}
	tab := tm.tabs[tm.activeIdx]
	if tab.vt == nil {
		tm.mu.Unlock()
		return
	}
	rows := int(tm.rows)
	cols := int(tm.cols)
	tm.mu.Unlock()

	contentRows := rows - 1
	if contentRows < 1 {
		contentRows = 1
	}

	// Read screen state from VT emulator under its lock.
	// When cursor is visible, save its position — this is the child's
	// intended cursor location (after CUP + \x1b[?25h). We'll use this
	// saved position for rendering even when a subsequent hide+content
	// write has moved the live cursor to end-of-content.
	scrollMode := tm.isScrollMode()
	tm.mu.Lock()
	scrollOffset := tm.scrollOffset
	commandMode := tm.commandMode
	tm.mu.Unlock()

	tab.vt.Lock()
	var screenContent string
	var liveGridSnap [][]vt10x.Glyph
	if scrollMode {
		liveGridSnap = snapshotLiveGrid(tab.vt, cols, contentRows)
	} else {
		screenContent = renderVTScreen(tab.vt, cols, contentRows)
	}
	cursor := tab.vt.Cursor()
	vtCursorVisible := tab.vt.CursorVisible()
	vtMode := tab.vt.Mode()
	tab.vt.Unlock()

	if scrollMode {
		sbTail := tab.sb.snapshotTail(scrollOffset + contentRows)
		screenContent = composeScrollbackView(sbTail, liveGridSnap, cols, contentRows, scrollOffset)
		vtCursorVisible = false
	}

	curX, curY, showCursor := resolveRenderCursor(
		tab,
		cursor.X,
		cursor.Y,
		vtCursorVisible,
		tab.cursorVisible.Load(),
	)
	tm.traceClaudeCursorf(tab, "render_decision vt_cursor=(%d,%d) vt_visible=%t raw_visible=%t saved_valid=%t saved=(%d,%d) render=(%d,%d) show=%t",
		cursor.X, cursor.Y, vtCursorVisible, tab.cursorVisible.Load(),
		tab.cursorSavedValid.Load(), tab.cursorSavedX.Load(), tab.cursorSavedY.Load(),
		curX, curY, showCursor)
	if vtMode&vt10x.ModeMouseMask == 0 {
		// Harness hasn't asked for mouse reporting, so the host owns the
		// mouse. Enable SGR-encoded button reporting so we can capture
		// tab-bar clicks and wheel events (for scrollback) from the real
		// terminal — without that, mouse escapes never reach bifrost at
		// all and host-side wheel scrolling is impossible.
		vtMode |= vt10x.ModeMouseButton | vt10x.ModeMouseSgr
	}

	tabBar := tm.buildTabBarString()

	// Composite the full frame
	var frame strings.Builder
	frame.Grow(len(screenContent) + len(tabBar) + 128)
	frame.WriteString(tm.syncHostInputModes(vtMode))
	frame.WriteString("\x1b[?2026h") // begin synchronized update
	frame.WriteString("\x1b[?25l")   // hide cursor during render
	frame.WriteString("\x1b[r")      // reset scroll region (clear any DECSTBM left by child/chooser)
	frame.WriteString("\x1b[H")      // cursor to home (top-left)
	frame.WriteString(screenContent) // VT emulator content (rows-1 lines)
	if commandMode {
		frame.WriteString(tm.renderCommandPopup(rows, cols))
		showCursor = false
	}
	fmt.Fprintf(&frame, "\x1b[%d;1H", rows) // position on last row
	frame.WriteString(tabBar)               // tab bar

	// Position cursor using the render-resolution policy for the active tab.
	fmt.Fprintf(&frame, "\x1b[%d;%dH", curY+1, curX+1)
	if showCursor {
		if shape := tab.cursorShape.Load(); shape >= 0 {
			fmt.Fprintf(&frame, "\x1b[%d q", shape)
		}
		frame.WriteString("\x1b[?25h")
	}
	frame.WriteString("\x1b[?2026l") // end synchronized update

	tm.writeString(frame.String())
}

// VT attribute flags — mirrors unexported vt10x constants.
const (
	vtAttrReverse   int16 = 1 << 0
	vtAttrUnderline int16 = 1 << 1
	vtAttrBold      int16 = 1 << 2
	vtAttrItalic    int16 = 1 << 4
	vtAttrBlink     int16 = 1 << 5
)

// renderVTScreen extracts styled content from a VT emulator's cell grid,
// producing ANSI-escaped output suitable for writing to the real terminal.
// The caller must hold the VT emulator's lock.
func renderVTScreen(vt vt10x.View, cols, rows int) string {
	var b strings.Builder
	b.Grow(cols * rows * 3)

	vtCols, vtRows := vt.Size()

	var prevFG, prevBG vt10x.Color
	var prevMode int16
	firstCell := true

	for y := 0; y < rows; y++ {
		if y > 0 {
			b.WriteString("\x1b[0m\r\n")
			prevFG, prevBG, prevMode = 0, 0, 0
			firstCell = true
		}
		for x := 0; x < cols; x++ {
			if y < vtRows && x < vtCols {
				g := vt.Cell(x, y)

				if firstCell || g.FG != prevFG || g.BG != prevBG || g.Mode != prevMode {
					writeStyleSequence(&b, g)
					prevFG, prevBG, prevMode = g.FG, g.BG, g.Mode
					firstCell = false
				}

				ch := g.Char
				if ch == 0 {
					ch = ' '
				}
				b.WriteRune(ch)
			} else {
				// Outside VT grid — emit a blank with default style
				if firstCell || prevFG != vt10x.DefaultFG || prevBG != vt10x.DefaultBG || prevMode != 0 {
					b.WriteString("\x1b[0m")
					prevFG, prevBG, prevMode = vt10x.DefaultFG, vt10x.DefaultBG, 0
					firstCell = false
				}
				b.WriteByte(' ')
			}
		}
	}
	b.WriteString("\x1b[0m")
	return b.String()
}

// renderCommandPopup draws the Ctrl+B tab selector overlay on top of the active
// tab frame. The overlay lists all existing tabs plus a final new-tab action.
func (tm *TabManager) renderCommandPopup(rows, cols int) string {
	tm.mu.Lock()
	tabs := make([]*Tab, len(tm.tabs))
	copy(tabs, tm.tabs)
	active := tm.activeIdx
	selected := tm.commandIdx
	tm.mu.Unlock()

	if selected < 0 {
		selected = 0
	}
	maxSelection := len(tabs)
	if selected > maxSelection {
		selected = maxSelection
	}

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
	if len(tabs) < maxTabRows {
		maxTabRows = len(tabs)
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

	inner := width - 2
	visibleTabs := height - 5
	if visibleTabs < 0 {
		visibleTabs = 0
	}
	if visibleTabs > len(tabs) {
		visibleTabs = len(tabs)
	}
	start := 0
	if selected < len(tabs) && visibleTabs > 0 {
		start, _ = commandPopupScrollWindow(selected, len(tabs), visibleTabs)
	}
	end := start + visibleTabs
	if end > len(tabs) {
		end = len(tabs)
	}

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

// writeStyleSequence emits an SGR reset + attribute/color sequence for a glyph.
// vt10x pre-applies reverse to stored colors, except the default-FG/default-BG
// case where a reverse-video space must still emit SGR 7 to stay visible.
func writeStyleSequence(b *strings.Builder, g vt10x.Glyph) {
	b.WriteString("\x1b[0")

	if g.Mode&vtAttrReverse != 0 && g.FG == vt10x.DefaultBG && g.BG == vt10x.DefaultFG {
		b.WriteString(";7")
	}
	if g.Mode&vtAttrBold != 0 {
		b.WriteString(";1")
	}
	if g.Mode&vtAttrItalic != 0 {
		b.WriteString(";3")
	}
	if g.Mode&vtAttrUnderline != 0 {
		b.WriteString(";4")
	}
	if g.Mode&vtAttrBlink != 0 {
		b.WriteString(";5")
	}

	writeColor(b, g.FG, false)
	writeColor(b, g.BG, true)

	b.WriteByte('m')
}

// writeColor appends an SGR color parameter for a vt10x Color value.
func writeColor(b *strings.Builder, c vt10x.Color, bg bool) {
	if c == vt10x.DefaultFG || c == vt10x.DefaultBG || c == vt10x.DefaultCursor {
		return // default — omit, reset already handles it
	}
	if bg {
		switch {
		case c < 8:
			fmt.Fprintf(b, ";%d", 40+c)
		case c < 16:
			fmt.Fprintf(b, ";%d", 100+c-8)
		case c < 256:
			fmt.Fprintf(b, ";48;5;%d", c)
		default:
			fmt.Fprintf(b, ";48;2;%d;%d;%d", (c>>16)&0xFF, (c>>8)&0xFF, c&0xFF)
		}
	} else {
		switch {
		case c < 8:
			fmt.Fprintf(b, ";%d", 30+c)
		case c < 16:
			fmt.Fprintf(b, ";%d", 90+c-8)
		case c < 256:
			fmt.Fprintf(b, ";38;5;%d", c)
		default:
			fmt.Fprintf(b, ";38;2;%d;%d;%d", (c>>16)&0xFF, (c>>8)&0xFF, c&0xFF)
		}
	}
}

func usesAppDrawnCursor(tab *Tab) bool {
	if tab == nil {
		return false
	}
	return strings.HasPrefix(tab.label, "Claude Code") || strings.HasPrefix(tab.label, "Gemini CLI")
}

func resolveRenderCursor(tab *Tab, vtCursorX, vtCursorY int, vtCursorVisible, rawCursorVisible bool) (int, int, bool) {
	if usesAppDrawnCursor(tab) {
		// Claude and Gemini render their own prompt cursor in-band (for
		// example via a reverse-video space) and can park the real terminal
		// cursor elsewhere after redraws. Rendering a separate host cursor on
		// top of that VT content causes the visible block to drift or pick up
		// the wrong terminal-default color.
		return vtCursorX, vtCursorY, false
	}

	showCursor := vtCursorVisible || rawCursorVisible
	curX, curY := vtCursorX, vtCursorY
	if !vtCursorVisible && rawCursorVisible && tab != nil && tab.cursorSavedValid.Load() {
		curX = int(tab.cursorSavedX.Load())
		curY = int(tab.cursorSavedY.Load())
	}
	return curX, curY, showCursor
}
