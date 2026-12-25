//go:build !windows

package runtime

import (
	"github.com/maximhq/vt10x"
)

func (tm *TabManager) isScrollMode() bool {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	return tm.scrollMode
}

// hostOwnsMouse reports whether the active harness has *not* requested
// mouse reporting. When it hasn't, the host is free to consume mouse
// events (e.g. wheel-up to enter scrollback) without breaking the
// harness's interactive mouse handling.
func (tm *TabManager) hostOwnsMouse() bool {
	tm.mu.Lock()
	if tm.activeIdx >= len(tm.tabs) {
		tm.mu.Unlock()
		return true
	}
	tab := tm.tabs[tm.activeIdx]
	tm.mu.Unlock()
	if tab == nil || tab.vt == nil {
		return true
	}
	tab.vt.Lock()
	mode := tab.vt.Mode()
	tab.vt.Unlock()
	return mode&vt10x.ModeMouseMask == 0
}

// wheelLinesPerNotch is how many lines a single wheel notch scrolls in
// scrollback. Matches common defaults across terminal emulators.
const wheelLinesPerNotch = 3

// handleWheelEvent maps wheel-up/wheel-down to scroll-offset changes.
// Returns true if the event was consumed by host-side scrolling and
// should not be forwarded to the harness PTY.
func (tm *TabManager) handleWheelEvent(ev mouseEvent) bool {
	if !ev.wheel || !ev.press {
		// Wheel-release events under SGR encoding are noise to us.
		return ev.wheel
	}

	switch ev.button {
	case 0: // wheel up
		if !tm.isScrollMode() {
			tm.enterScrollMode()
		}
		tm.adjustScrollOffset(wheelLinesPerNotch)
		return true
	case 1: // wheel down
		if tm.isScrollMode() {
			tm.adjustScrollOffset(-wheelLinesPerNotch)
			return true
		}
		// Not scrolling and host owns the wheel — swallow rather than
		// forwarding, so the harness doesn't see phantom mouse traffic
		// it never asked for.
		return true
	}
	return false
}

// enterScrollMode freezes the active tab's view at the current frame and
// switches input handling into scrollback browsing. Caller should not
// already hold tm.mu.
func (tm *TabManager) enterScrollMode() {
	tm.mu.Lock()
	if len(tm.tabs) == 0 || tm.activeIdx >= len(tm.tabs) {
		tm.mu.Unlock()
		return
	}
	tm.commandMode = false
	tm.scrollMode = true
	tm.scrollOffset = 0
	tm.needsRender = true
	tm.mu.Unlock()
}

// exitScrollMode returns to live-follow rendering of the active tab.
func (tm *TabManager) exitScrollMode() {
	tm.mu.Lock()
	tm.scrollMode = false
	tm.scrollOffset = 0
	tm.needsRender = true
	tm.mu.Unlock()
}

// onScrollbackGrow is invoked by the vt10x scroll-up callback after rows
// have been appended to a tab's scrollback. When the user is currently
// browsing that tab in scroll mode, we bump scrollOffset by the same
// amount so the visible window stays anchored on the same content rows
// instead of drifting upward as new evictions push the stream forward.
// Called with neither tm.mu nor the vt10x lock held by us — vt10x holds
// its own lock when invoking the callback, so we must not call back into
// vt10x from here.
func (tm *TabManager) onScrollbackGrow(tab *Tab, added int) {
	if added <= 0 {
		return
	}
	tm.mu.Lock()
	defer tm.mu.Unlock()
	if !tm.scrollMode || tm.activeIdx >= len(tm.tabs) || tm.tabs[tm.activeIdx] != tab {
		return
	}
	tm.scrollOffset += added
	if sbLen := tab.sb.length(); tm.scrollOffset > sbLen {
		tm.scrollOffset = sbLen
	}
	tm.needsRender = true
}

// adjustScrollOffset shifts the scrollback view by delta lines (positive =
// scroll up into history, negative = scroll back toward live). Clamps to
// the valid range and exits scroll mode when the user reaches the bottom
// by scrolling down. Caller should not already hold tm.mu.
func (tm *TabManager) adjustScrollOffset(delta int) {
	tm.mu.Lock()
	if !tm.scrollMode || tm.activeIdx >= len(tm.tabs) {
		tm.mu.Unlock()
		return
	}
	tab := tm.tabs[tm.activeIdx]
	tm.mu.Unlock()

	sbLen := 0
	if tab.sb != nil {
		sbLen = tab.sb.length()
	}
	maxOffset := sbLen // can scroll up until the top of scrollback reaches the top of the view
	if maxOffset < 0 {
		maxOffset = 0
	}

	tm.mu.Lock()
	newOffset := tm.scrollOffset + delta
	if newOffset <= 0 {
		// Scrolled down past live — exit scroll mode entirely.
		tm.scrollMode = false
		tm.scrollOffset = 0
	} else {
		if newOffset > maxOffset {
			newOffset = maxOffset
		}
		tm.scrollOffset = newOffset
	}
	tm.needsRender = true
	tm.mu.Unlock()
}

// handleScrollKey dispatches a token while in scroll mode. Returns true
// when the token was consumed (i.e. not to be forwarded). Any unknown key
// exits scroll mode without consuming further input.
func (tm *TabManager) handleScrollKey(token []byte) bool {
	if len(token) == 0 {
		return true
	}

	tm.mu.Lock()
	contentRows := int(tm.rows) - 1
	tm.mu.Unlock()
	if contentRows < 1 {
		contentRows = 1
	}
	page := contentRows - 1
	if page < 1 {
		page = 1
	}

	// Single-byte tokens.
	if len(token) == 1 {
		switch token[0] {
		case 'q', 0x1b, '\r', '\n':
			tm.exitScrollMode()
			return true
		case 'k':
			tm.adjustScrollOffset(1)
			return true
		case 'j':
			tm.adjustScrollOffset(-1)
			return true
		case 'b', 0x15: // Ctrl+U
			tm.adjustScrollOffset(page)
			return true
		case ' ', 0x04: // Ctrl+D
			tm.adjustScrollOffset(-page)
			return true
		case 'g':
			tm.adjustScrollOffset(1 << 30)
			return true
		case 'G':
			tm.exitScrollMode()
			return true
		}
		return true // swallow anything else while in scroll mode
	}

	// Multi-byte CSI tokens.
	switch string(token) {
	case "\x1b[A": // Up arrow
		tm.adjustScrollOffset(1)
		return true
	case "\x1b[B": // Down arrow
		tm.adjustScrollOffset(-1)
		return true
	case "\x1b[5~": // PageUp
		tm.adjustScrollOffset(page)
		return true
	case "\x1b[6~": // PageDown
		tm.adjustScrollOffset(-page)
		return true
	case "\x1b[H", "\x1b[1~": // Home
		tm.adjustScrollOffset(1 << 30)
		return true
	case "\x1b[F", "\x1b[4~": // End
		tm.exitScrollMode()
		return true
	}
	return true
}
