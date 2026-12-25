//go:build !windows

package runtime

import (
	"context"
	"fmt"
	"strings"

	"golang.org/x/term"
)

func (tm *TabManager) isCommandMode() bool {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	return tm.commandMode
}

func (tm *TabManager) shouldExitWithoutTabs() bool {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	return len(tm.tabs) == 0 && !tm.commandMode && !tm.quitConfirm
}

func (tm *TabManager) hasTabs() bool {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	return len(tm.tabs) > 0
}

func (tm *TabManager) enterCommandMode() {
	tm.mu.Lock()
	tm.commandMode = true
	tm.quitConfirm = false
	if len(tm.tabs) == 0 {
		tm.commandIdx = 0
	} else if tm.activeIdx >= 0 && tm.activeIdx < len(tm.tabs) {
		tm.commandIdx = tm.activeIdx
	} else {
		tm.commandIdx = 0
	}
	tm.needsRender = true
	hasTabs := len(tm.tabs) > 0
	tm.mu.Unlock()

	if !hasTabs {
		tm.writeString("\x1b[2J\x1b[H")
		tm.drawTabBar()
		return
	}
	tm.renderFrame()
}

func (tm *TabManager) exitCommandMode() {
	tm.mu.Lock()
	tm.commandMode = false
	tm.commandIdx = 0
	tm.quitConfirm = false
	tm.needsRender = true
	tm.mu.Unlock()
}

func (tm *TabManager) handleCommandKey(ctx context.Context, newTabFn NewTabFunc, termState *term.State, b byte) error {
	switch {
	case b == 0x03:
		if tm.handleHomeCtrlC() {
			tm.signalClose()
		}
	case b == ' ':
		if tm.hasStickyErrorNotice() {
			tm.clearNoticeAndStayInCommandMode()
			return nil
		}
		tm.clearNoticeAndResume()
	case b == 0x1b || b == prefix || b == tmuxSafePrefix:
		return tm.backOutOfCommandMode(ctx, newTabFn, termState, b)
	case b == '\r' || b == '\n':
		return tm.acceptCommandSelection(ctx, newTabFn, termState)
	case b >= '1' && b <= '9':
		tm.switchTabAndResume(int(b - '1'))
	case b == 'n' || b == 'N':
		return tm.openNewTab(ctx, newTabFn, termState)
	case isEditSessionKey(b):
		return tm.openCurrentTabChooser(ctx, newTabFn, termState)
	case b == 'x' || b == 'X' || b == 'w' || b == 'W':
		tm.closeCurrentTab()
	case commandSelectionStep(b) != 0:
		tm.moveCommandSelection(commandSelectionStep(b))
	case b == 'u' || b == 'U':
		if tm.updateVersion != "" {
			return ErrUpdateRequested
		}
		tm.emitNotice(TabNoticeInfo, "already up to date")
	case b == '[':
		tm.enterScrollMode()
	}
	return nil
}

// backOutOfCommandMode handles Esc and the prefix keys: it closes what is in
// front, down to command mode itself.
func (tm *TabManager) backOutOfCommandMode(ctx context.Context, newTabFn NewTabFunc, termState *term.State, b byte) error {
	if b == 0x1b && tm.hasStickyErrorNotice() {
		tm.clearNoticeAndStayInCommandMode()
		return nil
	}
	tm.mu.Lock()
	if tm.quitConfirm {
		tm.quitConfirm = false
		tm.needsRender = true
		tm.mu.Unlock()
		tm.writeString("\x1b[2J\x1b[H")
		tm.drawHomeOverlay()
		tm.drawTabBar()
		return nil
	}
	tm.mu.Unlock()
	if tm.hasStickyErrorNotice() {
		return nil
	}
	if !tm.hasTabs() {
		if b == 0x1b {
			return tm.openNewTab(ctx, newTabFn, termState)
		}
		tm.drawTabBar()
		return nil
	}
	tm.exitCommandMode()
	return nil
}

// acceptCommandSelection handles Enter in command mode.
func (tm *TabManager) acceptCommandSelection(ctx context.Context, newTabFn NewTabFunc, termState *term.State) error {
	if tm.hasStickyErrorNotice() {
		return nil
	}
	if !tm.hasTabs() {
		return tm.openNewTab(ctx, newTabFn, termState)
	}
	if tm.commandSelectionIsNewTab() {
		return tm.openNewTab(ctx, newTabFn, termState)
	}
	tm.switchTabAndResume(tm.currentCommandTabIndex())
	return nil
}

// commandSelectionStep returns how far a key moves the popup selection, or 0
// for other keys.
func commandSelectionStep(b byte) int {
	switch b {
	case 'l', 'L', 'j', 'J', '\t':
		return 1
	case 'h', 'H', 'k', 'K', 'p', 'P':
		return -1
	}
	return 0
}

func isEditSessionKey(b byte) bool {
	return b == 'e' || b == 'E'
}

// currentCommandTabIndex returns the selected tab index in the command popup,
// clamped to an existing tab row.
func (tm *TabManager) currentCommandTabIndex() int {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	if len(tm.tabs) == 0 {
		return -1
	}
	if tm.commandIdx < 0 {
		return 0
	}
	if tm.commandIdx >= len(tm.tabs) {
		return len(tm.tabs) - 1
	}
	return tm.commandIdx
}

// commandSelectionIsNewTab reports whether the command popup cursor is on the
// synthetic row that opens the chooser for a new tab.
func (tm *TabManager) commandSelectionIsNewTab() bool {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	return tm.commandIdx >= len(tm.tabs)
}

// drawHomeOverlay renders the Home screen content used when no harness tabs are
// active.
func (tm *TabManager) drawHomeOverlay() {
	tm.mu.Lock()
	rows := int(tm.rows)
	cols := int(tm.cols)
	confirm := tm.quitConfirm
	tm.mu.Unlock()

	message := "Bifrost CLI"
	detail := "Home"
	if confirm {
		message = "Quit Bifrost?"
		detail = "Press Ctrl+C again to quit, or Esc to cancel"
	}

	row := rows / 2
	if row < 1 {
		row = 1
	}
	var b strings.Builder
	fmt.Fprintf(&b, "\x1b[%d;%dH\x1b[1;36m%s\x1b[0m", row, centerColumn(cols, message), message)
	fmt.Fprintf(&b, "\x1b[%d;%dH\x1b[2m%s\x1b[0m", row+1, centerColumn(cols, detail), detail)
	tm.writeString(b.String())
}

// centerColumn returns a 1-based column that centers text in the terminal.
func centerColumn(cols int, text string) int {
	col := (cols-len(text))/2 + 1
	if col < 1 {
		return 1
	}
	return col
}

// moveCommandSelection moves the command popup cursor across existing tabs and
// the trailing "New tab" action row.
func (tm *TabManager) moveCommandSelection(delta int) {
	tm.mu.Lock()
	total := len(tm.tabs) + 1 // final row opens a new tab; always >= 1
	tm.commandIdx = (tm.commandIdx + delta + total) % total
	tm.needsRender = true
	tm.mu.Unlock()
	tm.renderFrame()
}
