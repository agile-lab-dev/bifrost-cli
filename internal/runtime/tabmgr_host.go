//go:build !windows

package runtime

import (
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/creack/pty"
	"github.com/maximhq/vt10x"
	"golang.org/x/term"

	"github.com/maximhq/bifrost/cli/internal/envvar"
)

// handleResize updates dimensions, resizes all VT emulators and PTYs,
// and triggers a re-render.
func (tm *TabManager) handleResize() {
	c, r, err := term.GetSize(int(os.Stdout.Fd()))
	if err != nil {
		return
	}
	cols, rows := normalizeTerminalSize(c, r)

	tm.mu.Lock()
	tm.rows, tm.cols = rows, cols
	tabs := make([]*Tab, len(tm.tabs))
	copy(tabs, tm.tabs)
	tm.needsRender = true
	tm.mu.Unlock()

	contentRows := tm.contentRows()
	sz := &pty.Winsize{Rows: contentRows, Cols: cols}
	for _, tab := range tabs {
		if tab.vt != nil {
			// Resize is self-locking
			tab.vt.Resize(int(cols), int(contentRows))
		}
		if !tab.exited.Load() && tab.ptmx != nil {
			_ = pty.Setsize(tab.ptmx, sz)
		}
	}
	// When paused (chooser active), the chooser's View includes the tab bar
	// via TabBarLine — Bubble Tea redraws it as part of its own render cycle.
}

func (tm *TabManager) initCursorTrace() {
	path := strings.TrimSpace(os.Getenv(envvar.ClaudeCursorTrace))
	if path == "" {
		return
	}

	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		if tm.stderr != nil {
			fmt.Fprintf(tm.stderr, "bifrost: failed to open Claude cursor trace %q: %v\n", path, err)
		}
		return
	}
	tm.cursorTrace = f
	tm.traceSystemf("cursor_trace_enabled path=%q", path)
}

func (tm *TabManager) closeCursorTrace() {
	if tm == nil || tm.cursorTrace == nil {
		return
	}
	tm.cursorTraceMu.Lock()
	defer tm.cursorTraceMu.Unlock()
	_ = tm.cursorTrace.Close()
	tm.cursorTrace = nil
}

func (tm *TabManager) traceSystemf(format string, args ...any) {
	if tm == nil || tm.cursorTrace == nil {
		return
	}
	tm.cursorTraceMu.Lock()
	defer tm.cursorTraceMu.Unlock()
	fmt.Fprintf(tm.cursorTrace, "%s system "+format+"\n", append([]any{time.Now().Format(time.RFC3339Nano)}, args...)...)
}

func (tm *TabManager) traceClaudeCursorf(tab *Tab, format string, args ...any) {
	if tm == nil || tm.cursorTrace == nil || !strings.HasPrefix(tab.label, "Claude Code") {
		return
	}
	tm.cursorTraceMu.Lock()
	defer tm.cursorTraceMu.Unlock()
	prefixArgs := []any{time.Now().Format(time.RFC3339Nano), tab.label}
	fmt.Fprintf(tm.cursorTrace, "%s tab=%q "+format+"\n", append(prefixArgs, args...)...)
}

func (tm *TabManager) traceClaudeCursorBytes(tab *Tab, kind string, data []byte) {
	if tm == nil || tm.cursorTrace == nil || !strings.HasPrefix(tab.label, "Claude Code") {
		return
	}
	tm.traceClaudeCursorf(tab, "%s %s", kind, summarizeTraceBytes(data))
}

func summarizeTraceBytes(data []byte) string {
	if len(data) == 0 {
		return "len=0"
	}

	const maxDump = 96
	dump := data
	if len(dump) > maxDump {
		dump = dump[:maxDump]
	}

	suffix := ""
	if len(dump) < len(data) {
		suffix = "..."
	}

	return fmt.Sprintf("len=%d sample_hex=%x%s sample_q=%q%s", len(data), dump, suffix, dump, suffix)
}

func (tm *TabManager) contentRows() uint16 {
	if tm.rows <= 1 {
		return 1
	}
	return tm.rows - 1 // bottom tab bar
}

func normalizeTerminalSize(cols, rows int) (uint16, uint16) {
	if cols < 20 {
		cols = 20
	}
	if rows < 2 {
		rows = 2
	}
	return uint16(cols), uint16(rows)
}

func (tm *TabManager) writeString(s string) {
	tm.outputMu.Lock()
	defer tm.outputMu.Unlock()
	_, _ = io.WriteString(tm.stdout, s)
}

func (tm *TabManager) resetHostInputModes() {
	seq := tm.syncHostInputModes(0) + hostKeyboardResetSequence() + hostCursorResetSequence()
	if seq == "" {
		return
	}
	tm.writeString(seq)
}

func (tm *TabManager) syncHostInputModes(mode vt10x.ModeFlag) string {
	desired := mode & hostTrackedVTModeMask

	tm.mu.Lock()
	current := tm.hostVTMode
	if current == desired {
		tm.mu.Unlock()
		return ""
	}
	tm.hostVTMode = desired
	tm.mu.Unlock()

	return hostInputModeSequence(desired)
}

func hostInputModeSequence(mode vt10x.ModeFlag) string {
	var b strings.Builder

	// Always clear tracked modes first so switching between mouse protocols
	// can't leave stale tracking enabled on the host terminal.
	b.WriteString("\x1b[?1006l\x1b[?1004l\x1b[?1003l\x1b[?1002l\x1b[?1000l\x1b[?9l")

	if mode&vt10x.ModeFocus != 0 {
		b.WriteString("\x1b[?1004h")
	}
	if mode&vt10x.ModeMouseSgr != 0 {
		b.WriteString("\x1b[?1006h")
	}

	switch {
	case mode&vt10x.ModeMouseMany != 0:
		b.WriteString("\x1b[?1003h")
	case mode&vt10x.ModeMouseMotion != 0:
		b.WriteString("\x1b[?1002h")
	case mode&vt10x.ModeMouseButton != 0:
		b.WriteString("\x1b[?1000h")
	case mode&vt10x.ModeMouseX10 != 0:
		b.WriteString("\x1b[?9h")
	}

	return b.String()
}

func hostKeyboardResetSequence() string {
	// Pop kitty keyboard protocol enhancements before handing control back to
	// Bubble Tea or the host shell. This fixes chooser key handling without
	// spraying broader terminal-keyboard mode resets into every terminal.
	return "\x1b[<u"
}

func hostCursorResetSequence() string {
	// Restore a visible default cursor in case the child CLI hid it or left a
	// custom DECSCUSR shape behind.
	return "\x1b[0 q\x1b[?25h"
}
