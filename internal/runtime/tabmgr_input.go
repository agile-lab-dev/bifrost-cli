//go:build !windows

package runtime

import (
	"context"
	"os"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/term"
)

// stdinResult carries data from the dedicated stdin-reading goroutine.
type stdinResult struct {
	data []byte
	err  error
}

// prefix is the primary bifrost prefix key: Ctrl+B (0x02). When pressed, PTY
// output is frozen and bifrost enters tab mode.
const prefix = 0x02

// tmuxSafePrefix is an alternate prefix key: Ctrl+G (0x07). tmux consumes
// Ctrl+B by default, so this gives users a one-press tab selector inside tmux.
const tmuxSafePrefix = 0x07

// inputLoop is the main event loop that reads stdin and dispatches to tabs or hotkeys.
//
// Global keybindings (always active):
//
//	Ctrl+1…9    — jump to tab N
//	Ctrl+Tab    — cycle to next tab
//	Ctrl+B      — toggle tab command mode
//	Ctrl+G      — toggle tab command mode; useful inside tmux
//
// Keybindings while in tab command mode (^B prefix):
//
//	N               — open new tab (shows chooser)
//	E               — edit the current session
//	X               — close current tab
//	H/L or J/K      — move left/right
//	1…9             — jump to tab N
//	U               — update bifrost (if available)
//	Esc/Enter/Ctrl+B/Ctrl+G — resume the active tab
func (tm *TabManager) inputLoop(ctx context.Context, newTabFn NewTabFunc, termState *term.State) error {
	pending := make([]byte, 0, 4096)

	for {
		if tm.shouldExitWithoutTabs() {
			return nil
		}

		if len(pending) == 0 {
			if err := tm.waitForInput(ctx, &pending); err != nil {
				return err
			}
		}

		for len(pending) > 0 {
			token, consumed, isPrefix, complete := nextInputToken(pending)
			if !complete {
				if err := tm.waitForInput(ctx, &pending); err != nil {
					return err
				}
				break
			}
			pending = pending[consumed:]

			if isTerminalResponse(token) {
				continue
			}

			if tm.clearStickyErrorOnEscape(token) {
				continue
			}

			// Mouse events must run before the scroll-mode catch-all so
			// wheel notches reach handleWheelEvent instead of being
			// swallowed by handleScrollKey as an unknown CSI sequence.
			if tm.handleMouseToken(token) {
				continue
			}

			if tm.isScrollMode() {
				tm.handleScrollKey(token)
				continue
			}

			if isPrefix {
				if tm.isCommandMode() {
					if err := tm.handleCommandKey(ctx, newTabFn, termState, token[0]); err != nil {
						return err
					}
				} else {
					tm.enterCommandMode()
				}
				continue
			}

			if tm.handleTabShortcut(token) {
				continue
			}

			if tm.isCommandMode() {
				if err := tm.handleCommandToken(ctx, newTabFn, termState, token); err != nil {
					return err
				}
				continue
			}

			tm.forwardInput(token)
		}
	}
}

// handleMouseToken handles a mouse report that bifrost keeps for itself. It
// reports false for other input, and for a mouse report the harness asked for.
func (tm *TabManager) handleMouseToken(token []byte) bool {
	ev, ok := parseMouseEvent(token)
	if !ok {
		return false
	}
	if tm.handleTabBarMouseEvent(ev) {
		if tm.isScrollMode() {
			tm.exitScrollMode()
		}
		return true
	}
	if ev.wheel && (tm.isScrollMode() || tm.hostOwnsMouse()) {
		if tm.handleWheelEvent(ev) {
			return true
		}
	}
	if tm.isCommandMode() {
		return true
	}
	if tm.isScrollMode() {
		// Non-wheel mouse activity while browsing scrollback
		// shouldn't reach the harness or jump the view.
		return true
	}
	if tm.hostOwnsMouse() {
		// Host enabled mouse capture for tab-bar/wheel use,
		// but the harness never asked for it — don't forward
		// stray click/motion bytes it isn't equipped to parse.
		return true
	}
	return false
}

// handleTabShortcut handles the tab shortcuts that work in any mode.
func (tm *TabManager) handleTabShortcut(token []byte) bool {
	// Ctrl+1..9 — jump to tab (works in any mode)
	if idx := parseCtrlDigit(token); idx >= 0 {
		if tm.isCommandMode() {
			tm.exitCommandMode()
		}
		tm.switchTab(idx)
		return true
	}

	// Ctrl+Tab — cycle to next tab (works in any mode)
	if isCtrlTab(token) {
		if tm.isCommandMode() {
			tm.exitCommandMode()
		}
		tm.cycleTab()
		return true
	}
	return false
}

// handleCommandToken handles a token typed in tab command mode. Tokens that
// are not a command key are dropped.
func (tm *TabManager) handleCommandToken(ctx context.Context, newTabFn NewTabFunc, termState *term.State, token []byte) error {
	if b, ok := decodeCommandNavigationByte(token); ok {
		return tm.handleCommandKey(ctx, newTabFn, termState, b)
	}
	if b, ok := decodeCommandByte(token); ok {
		return tm.handleCommandKey(ctx, newTabFn, termState, b)
	}
	return nil
}

// forwardInput sends a token of typed input to the active tab, unless it is a
// Ctrl+C that closes the tab.
func (tm *TabManager) forwardInput(token []byte) {
	// Decode kitty keyboard protocol CSI u sequences into standard
	// terminal input before forwarding. This handles key release
	// events (dropped) and regular keys that were encoded as CSI u
	// because a child process enabled the kitty protocol.
	if isCSIu(token) {
		if decoded := decodeCSIu(token); decoded != nil {
			if tm.handleActiveCtrlC(decoded) {
				return
			}
			tm.forwardToActive(decoded)
		}
		return
	}

	if tm.handleActiveCtrlC(token) {
		return
	}
	tm.forwardToActive(token)
}

// readStdin sends what arrives on stdinPollFd to stdinCh until a read fails,
// discarding it while the chooser owns the terminal.
func (tm *TabManager) readStdin() {
	buf := make([]byte, 4096)
	for {
		// Yield stdin to the chooser while paused.
		for tm.stdinPaused.Load() {
			time.Sleep(10 * time.Millisecond)
		}
		n, err := tm.stdinPollFd.Read(buf)
		// Deadline-induced timeout — just retry.
		if err != nil && os.IsTimeout(err) {
			continue
		}
		// Re-check: may have been paused while blocked on Read.
		if tm.stdinPaused.Load() {
			if err != nil {
				return
			}
			continue // discard — chooser owns stdin
		}
		res := stdinResult{}
		if n > 0 {
			res.data = make([]byte, n)
			copy(res.data, buf[:n])
		}
		if err != nil {
			res.err = err
		}
		tm.stdinCh <- res
		if err != nil {
			return
		}
	}
}

// waitForInput blocks until stdin data arrives, the context is cancelled,
// or all tabs have closed — whichever comes first.
func (tm *TabManager) waitForInput(ctx context.Context, pending *[]byte) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-tm.closeCh:
		return nil
	case res := <-tm.stdinCh:
		if len(res.data) > 0 {
			*pending = append(*pending, res.data...)
		}
		return res.err
	}
}

// forwardToActive writes bytes to the active tab's PTY.
func (tm *TabManager) forwardToActive(data []byte) {
	tm.mu.Lock()
	var ptmx *os.File
	var tab *Tab
	if tm.activeIdx >= 0 && tm.activeIdx < len(tm.tabs) {
		tab = tm.tabs[tm.activeIdx]
		ptmx = tab.ptmx
		if isLikelyTypingInput(data) {
			noteTabUserInput(tab, time.Now())
		}
	}
	tm.mu.Unlock()
	tm.traceClaudeCursorBytes(tab, "stdin_forward", data)
	if ptmx != nil {
		_, _ = ptmx.Write(data)
	}
}

func isLikelyTypingInput(data []byte) bool {
	if len(data) == 0 {
		return false
	}

	if data[0] == 0x1b {
		return len(data) > 1 && isLikelyTypingInput(data[1:])
	}

	if len(data) == 1 {
		switch data[0] {
		case '\r', '\n', '\t', 0x7f:
			return true
		}
		return data[0] >= 0x20 && data[0] != 0x7f
	}

	r, _ := utf8.DecodeRune(data)
	return r != utf8.RuneError && !unicode.IsControl(r) && unicode.IsPrint(r)
}

func (tm *TabManager) handleActiveCtrlC(data []byte) bool {
	if len(data) == 1 && data[0] == 0x03 {
		// If the active tab's process has exited, one Ctrl+C is enough.
		tm.mu.Lock()
		var tab *Tab
		if tm.activeIdx >= 0 && tm.activeIdx < len(tm.tabs) {
			tab = tm.tabs[tm.activeIdx]
		}
		tm.mu.Unlock()
		if tab != nil && tab.exited.Load() {
			tm.resetCtrlC()
			tm.closeCurrentTab()
			return true
		}

		if tm.noteCtrlC(time.Now()) {
			tm.resetCtrlC()
			tm.closeCurrentTab()
			return true
		}
		return false
	}

	tm.resetCtrlC()
	return false
}

// handleHomeCtrlC manages Ctrl+C while Bifrost owns the Home/command screen.
// The first press opens a quit confirmation; the second confirms exit.
func (tm *TabManager) handleHomeCtrlC() bool {
	tm.mu.Lock()
	if len(tm.tabs) > 0 {
		tm.mu.Unlock()
		return false
	}
	if tm.quitConfirm {
		tm.mu.Unlock()
		return true
	}
	tm.commandMode = true
	tm.quitConfirm = true
	tm.needsRender = true
	tm.mu.Unlock()

	tm.writeString("\x1b[2J\x1b[H")
	tm.drawHomeOverlay()
	tm.drawTabBar()
	return false
}

func (tm *TabManager) noteCtrlC(now time.Time) bool {
	tm.mu.Lock()
	defer tm.mu.Unlock()

	forceClose := !tm.lastCtrlCAt.IsZero() && now.Sub(tm.lastCtrlCAt) <= tabCtrlCExitWindow
	tm.lastCtrlCAt = now
	return forceClose
}

func (tm *TabManager) resetCtrlC() {
	tm.mu.Lock()
	tm.lastCtrlCAt = time.Time{}
	tm.mu.Unlock()
}
