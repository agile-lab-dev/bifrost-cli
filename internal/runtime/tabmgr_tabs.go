//go:build !windows

package runtime

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/creack/pty"
	"github.com/maximhq/vt10x"
)

// addTab creates a new PTY session for the given spec, initializes a virtual
// terminal emulator, and starts reading PTY output into it.
func (tm *TabManager) addTab(ctx context.Context, spec LaunchSpec) error {
	tab, err := tm.createTab(ctx, spec)
	if err != nil {
		return err
	}

	tm.mu.Lock()
	tm.tabs = append(tm.tabs, tab)
	tm.activeIdx = len(tm.tabs) - 1
	tm.needsRender = true
	tm.mu.Unlock()

	tm.startTab(tab)
	return nil
}

func (tm *TabManager) createTab(ctx context.Context, spec LaunchSpec) (*Tab, error) {
	p, err := PrepareCommand(ctx, spec)
	if err != nil {
		return nil, err
	}

	contentRows := tm.contentRows()
	cols := tm.cols

	// Reserve the bottom row for the tab bar.
	ptmx, err := pty.StartWithSize(p.Cmd, &pty.Winsize{
		Rows: contentRows,
		Cols: cols,
	})
	if err != nil {
		if p.Cleanup != nil {
			p.Cleanup()
		}
		return nil, fmt.Errorf("start pty: %w", err)
	}

	// Build label: "harness" or "harness:worktree"
	label := spec.Harness.Label
	if wt := strings.TrimSpace(spec.Worktree); wt != "" {
		label += ":" + wt
	}

	tab := &Tab{
		id:        tm.nextID,
		label:     label,
		spec:      spec,
		ptmx:      ptmx,
		cmd:       p,
		startedAt: time.Now(),
		sb:        newScrollback(defaultScrollbackCap),
	}
	tab.vt = vt10x.New(
		vt10x.WithWriter(ptmx),
		vt10x.WithSize(int(cols), int(contentRows)),
		vt10x.WithOnScrollUp(func(rows [][]vt10x.Glyph, altScreen bool) {
			added := tab.sb.push(rows, altScreen)
			if added > 0 {
				tm.onScrollbackGrow(tab, added)
			}
		}),
	)
	tab.cursorVisible.Store(true)
	tm.nextID++

	return tab, nil
}

func (tm *TabManager) startTab(tab *Tab) {
	// Read PTY output into the VT emulator
	go tm.readPTY(tab)

	// Wait for process exit
	go func() {
		tab.exitErr = tab.cmd.Cmd.Wait()
		_ = tab.ptmx.Close()
		tab.exited.Store(true)
		if tab.cmd.Cleanup != nil {
			tab.cmd.Cleanup()
		}
		tm.removeTab(tab)
	}()
}

func (tm *TabManager) addPendingTab() (*Tab, int) {
	tm.mu.Lock()
	defer tm.mu.Unlock()

	prevActive := tm.activeIdx
	tab := &Tab{
		id:    tm.nextID,
		label: pendingTabLabel,
	}
	tm.nextID++
	tm.tabs = append(tm.tabs, tab)
	tm.activeIdx = len(tm.tabs) - 1
	tm.paused = true
	tm.commandMode = false

	return tab, prevActive
}

// removePendingTab removes the pending tab and restores the previous active tab.
func (tm *TabManager) removePendingTab(tab *Tab, restoreActive int) *Tab {
	tm.mu.Lock()
	defer tm.mu.Unlock()

	idx := -1
	for i, t := range tm.tabs {
		if t == tab {
			idx = i
			break
		}
	}
	if idx >= 0 {
		tm.tabs = append(tm.tabs[:idx], tm.tabs[idx+1:]...)
	}

	tm.paused = false
	tm.commandMode = false

	if len(tm.tabs) == 0 {
		return nil
	}

	if restoreActive >= 0 && restoreActive < len(tm.tabs) {
		tm.activeIdx = restoreActive
	} else if tm.activeIdx >= len(tm.tabs) {
		tm.activeIdx = len(tm.tabs) - 1
	}

	return tm.tabs[tm.activeIdx]
}

// saveCursor records the cursor position to draw for this tab.
func (tab *Tab) saveCursor(cursor vt10x.Cursor) {
	tab.cursorSavedX.Store(int32(cursor.X)) //nolint:gosec // G115: bounded by the terminal size
	tab.cursorSavedY.Store(int32(cursor.Y)) //nolint:gosec // G115: bounded by the terminal size
	tab.cursorSavedValid.Store(true)
}

// readPTY reads from a tab's PTY master and writes into its VT emulator.
// When the tab is active, it sets the dirty flag so the render loop
// composites a new frame.
func (tm *TabManager) readPTY(tab *Tab) {
	buf := make([]byte, 4096)
	for {
		n, err := tab.ptmx.Read(buf)
		if n > 0 {
			raw := buf[:n]
			tm.traceClaudeCursorBytes(tab, "pty_raw", raw)

			// Extract cursor shape (DECSCUSR) from raw PTY data before the
			// normalizer/vt10x swallow it.
			if shape := extractCursorShape(raw); shape >= 0 {
				tab.cursorShape.Store(shape)
			}
			if vis := extractCursorVisible(raw); vis >= 0 {
				tab.cursorVisible.Store(vis == 1)
			}

			// Normalize PTY output before it reaches vt10x so split CSI chunks
			// and colon-style SGR don't poison the emulator state.
			data := tab.normalizer.Normalize(raw)
			tm.traceClaudeCursorBytes(tab, "pty_normalized", data)
			screenChanged := false
			if len(data) > 0 {
				if idx := lastCursorShowIndex(data); idx >= 0 {
					showEnd := idx + len("\x1b[?25h")
					if showEnd > len(data) {
						showEnd = len(data)
					}

					// Capture the child's intended cursor position at the exact
					// moment it shows the cursor, before any later bytes in the
					// same chunk can move the live VT cursor elsewhere.
					_, _ = tab.vt.Write(data[:showEnd])
					tab.vt.Lock()
					cursor := tab.vt.Cursor()
					tab.vt.Unlock()
					tab.saveCursor(cursor)
					tm.traceClaudeCursorf(tab, "cursor_saved_from_show vt_cursor=(%d,%d)", cursor.X, cursor.Y)

					if showEnd < len(data) {
						_, _ = tab.vt.Write(data[showEnd:])
					}
				} else {
					// Write to VT emulator — self-locking, parses ANSI sequences.
					_, _ = tab.vt.Write(data)
				}

				if tab.cursorVisible.Load() {
					tab.vt.Lock()
					cursor := tab.vt.Cursor()
					vtVisible := tab.vt.CursorVisible()
					tab.vt.Unlock()
					tab.saveCursor(cursor)
					tm.traceClaudeCursorf(tab, "cursor_saved_visible_chunk vt_cursor=(%d,%d) vt_visible=%t raw_visible=%t",
						cursor.X, cursor.Y, vtVisible, tab.cursorVisible.Load())
				}

				tab.vt.Lock()
				vtCursor := tab.vt.Cursor()
				vtVisible := tab.vt.CursorVisible()
				tab.vt.Unlock()
				tm.traceClaudeCursorf(tab, "post_write vt_cursor=(%d,%d) vt_visible=%t raw_visible=%t saved_valid=%t saved=(%d,%d)",
					vtCursor.X, vtCursor.Y, vtVisible, tab.cursorVisible.Load(),
					tab.cursorSavedValid.Load(), tab.cursorSavedX.Load(), tab.cursorSavedY.Load())

				screenChanged = noteTabScreenChange(tab, time.Now())
			}

			// Only count standalone BEL bytes. OSC/title sequences commonly use
			// BEL as a terminator, and those should not surface as notifications.
			hasBEL := containsStandaloneBEL(raw, &tab.bellState)

			tm.mu.Lock()
			isActive := !tm.paused &&
				tm.activeIdx < len(tm.tabs) && tm.tabs[tm.activeIdx] == tab
			if isActive && screenChanged {
				tm.needsRender = true
			} else if hasBEL {
				tab.statusMu.Lock()
				tab.bell = true
				tab.statusMu.Unlock()
				tm.needsRender = true // redraw tab bar to show bell
			} else if screenChanged {
				tm.needsRender = true
			}
			tm.mu.Unlock()
		}
		if err != nil {
			return
		}
	}
}
