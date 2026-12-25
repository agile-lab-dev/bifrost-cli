//go:build !windows

package runtime

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/maximhq/vt10x"
)

var updateGolden = flag.Bool("update", false, "rewrite the golden files")

// rowStart matches where rendered output moves to another row.
var rowStart = regexp.MustCompile(`\x1b\[\d+;\d+H|\x1b\[H|\n`)

// golden compares got, byte for byte, with testdata/name.golden. The file holds
// one quoted line per cursor move. After an intended change, run:
//
//	go test ./internal/runtime -run Render -update
func golden(t *testing.T, name, got string) {
	t.Helper()
	var lines strings.Builder
	start := 0
	for _, at := range rowStart.FindAllStringIndex(got, -1) {
		cut := at[0]
		if got[cut] == '\n' {
			cut = at[1]
		}
		if cut > start {
			lines.WriteString(strconv.Quote(got[start:cut]) + "\n")
			start = cut
		}
	}
	lines.WriteString(strconv.Quote(got[start:]) + "\n")

	path := filepath.Join("testdata", name+".golden")
	if *updateGolden {
		if err := os.WriteFile(path, []byte(lines.String()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if lines.String() != string(want) {
		t.Errorf("%s differs:\n%s\nwant:\n%s", path, lines.String(), want)
	}
}

// renderManager shows the first of a Codex and a Pi tab on a 72x6 terminal.
func renderManager(t *testing.T, out *strings.Builder, output string) (*TabManager, *Tab) {
	t.Helper()
	first := vtTab(t, "Codex", 72, 5, output)
	first.cursorVisible.Store(true)
	return &TabManager{
		stdout: out, rows: 6, cols: 72, version: "1.2.3", needsRender: true,
		tabs: []*Tab{first, vtTab(t, "Pi", 72, 5, "")},
	}, first
}

// Not parallel: the tab bar reads TMUX.
func TestRenderFrame(t *testing.T) {
	t.Setenv("TMUX", "")
	const screen = "\x1b[1;31mred bold\x1b[0m plain\r\nsecond line"
	for _, test := range []struct {
		name   string
		output string
		setup  func(*TabManager, *Tab)
	}{
		{name: "live", output: screen},
		{name: "command", output: screen, setup: func(tm *TabManager, _ *Tab) { tm.commandMode, tm.rows = true, 10 }},
		{name: "scroll", output: screen, setup: func(tm *TabManager, tab *Tab) {
			tab.sb = scrollbackOf(t, "old one", "old two", "old three")
			tm.scrollMode, tm.scrollOffset = true, 2
			// The raw show-cursor flag still applies in scrollback, so drop it
			// to get a frame without a cursor.
			tab.cursorVisible.Store(false)
		}},
		// Current behaviour: scrollback shows the cursor if the child last showed it.
		{name: "scroll_live_cursor", output: screen, setup: func(tm *TabManager, tab *Tab) {
			tab.sb = scrollbackOf(t, "old one", "old two", "old three")
			tm.scrollMode, tm.scrollOffset = true, 2
		}},
		{name: "app_cursor", output: screen, setup: func(_ *TabManager, tab *Tab) {
			tab.label = "Claude Code"
			tab.cursorShape.Store(5)
		}},
		{name: "cursor_shape", output: screen, setup: func(_ *TabManager, tab *Tab) { tab.cursorShape.Store(5) }},
		{name: "cursor_saved", output: screen + "\x1b[?25l", setup: func(_ *TabManager, tab *Tab) {
			tab.saveCursor(vt10x.Cursor{X: 3, Y: 2})
		}},
		{name: "cursor_hidden", output: screen + "\x1b[?25l", setup: func(_ *TabManager, tab *Tab) {
			tab.cursorVisible.Store(false)
			tab.saveCursor(vt10x.Cursor{X: 3, Y: 2})
		}},
		{name: "harness_mouse", output: screen + "\x1b[?1003h\x1b[?1004h"},
		{name: "second_tab", output: screen, setup: func(tm *TabManager, _ *Tab) { tm.activeIdx = 1 }},
		{name: "one_row", output: screen, setup: func(tm *TabManager, _ *Tab) { tm.rows = 1 }},
	} {
		t.Run(test.name, func(t *testing.T) {
			var out strings.Builder
			tm, tab := renderManager(t, &out, test.output)
			if test.setup != nil {
				test.setup(tm, tab)
			}
			tm.renderFrame()
			golden(t, "frame_"+test.name, out.String())
			if tm.needsRender {
				t.Error("frame still pending")
			}
		})
	}
}

// Scrollback reaches further back than one screen.
func TestRenderFrameScrollsPastOneScreen(t *testing.T) {
	t.Parallel()

	var out strings.Builder
	tm, tab := renderManager(t, &out, "")
	tab.sb = scrollbackOf(t, "h01", "h02", "h03", "h04", "h05", "h06", "h07", "h08", "h09", "h10")
	tm.scrollMode, tm.scrollOffset = true, 8
	tm.renderFrame()
	for line, shown := range map[string]bool{"h02": false, "h03": true, "h07": true, "h08": false} {
		if strings.Contains(out.String(), line) != shown {
			t.Errorf("%s shown = %t in %q", line, !shown, out.String())
		}
	}
}

func TestRenderFrameSendsMouseModesOnce(t *testing.T) {
	t.Parallel()

	var out strings.Builder
	tm, _ := renderManager(t, &out, "")
	tm.renderFrame()
	first := out.Len()
	tm.needsRender = true
	tm.renderFrame()
	second := out.String()[first:]
	if !strings.Contains(out.String()[:first], "\x1b[?1000h") || strings.Contains(second, "\x1b[?1000h") {
		t.Errorf("frames = %q then %q", out.String()[:first], second)
	}
	if !strings.HasPrefix(second, "\x1b[?2026h") {
		t.Errorf("second frame = %q", second)
	}
}

func TestRenderFrameWritesNothing(t *testing.T) {
	t.Parallel()

	for name, setup := range map[string]func(*TabManager, *Tab){
		"nothing changed":  func(tm *TabManager, _ *Tab) { tm.needsRender = false },
		"paused":           func(tm *TabManager, _ *Tab) { tm.paused = true },
		"no active tab":    func(tm *TabManager, _ *Tab) { tm.activeIdx = len(tm.tabs) },
		"tab not yet live": func(_ *TabManager, tab *Tab) { tab.vt = nil },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var out strings.Builder
			tm, tab := renderManager(t, &out, "text")
			setup(tm, tab)
			pending := tm.needsRender
			tm.renderFrame()
			if out.Len() != 0 {
				t.Errorf("output = %q", out.String())
			}
			// A paused manager keeps the frame for when it resumes.
			if name == "paused" && tm.needsRender != pending {
				t.Error("pending frame dropped while paused")
			}
		})
	}
}

type traceBuffer struct{ strings.Builder }

func (*traceBuffer) Close() error { return nil }

func TestRenderFrameTracesCursorDecision(t *testing.T) {
	t.Parallel()

	var out strings.Builder
	tm, tab := renderManager(t, &out, "hi")
	tab.label = "Claude Code"
	trace := &traceBuffer{}
	tm.cursorTrace = trace
	tm.renderFrame()
	want := `tab="Claude Code" render_decision vt_cursor=(2,0) vt_visible=true raw_visible=true saved_valid=false saved=(0,0) render=(2,0) show=false` + "\n"
	if got := trace.String(); !strings.HasSuffix(got, " "+want) {
		t.Errorf("trace = %q", got)
	}
}

func TestRenderCommandPopup(t *testing.T) {
	t.Parallel()

	tabs := func(labels ...string) []*Tab {
		out := make([]*Tab, len(labels))
		for i, label := range labels {
			out[i] = &Tab{label: label}
		}
		return out
	}
	three := tabs("Codex", "Claude Code:feature", "Pi")
	var many []*Tab
	for i := range 12 {
		many = append(many, &Tab{label: fmt.Sprintf("agent-%d", i+1)})
	}
	long := tabs("Claude Code:a-worktree-with-a-name-far-too-long-for-the-popup-box")
	for _, test := range []struct {
		name             string
		tabs             []*Tab
		active, selected int
		rows, cols       int
	}{
		{name: "tabs", tabs: three, active: 1, rows: 24, cols: 80},
		{name: "new_tab_selected", tabs: three, active: 1, selected: 3, rows: 24, cols: 80},
		{name: "selection_above", tabs: three, selected: -5, rows: 24, cols: 80},
		{name: "selection_below", tabs: three, selected: 99, rows: 24, cols: 80},
		{name: "no_tabs", rows: 24, cols: 80},
		{name: "many_top", tabs: many, rows: 24, cols: 80},
		{name: "many_middle", tabs: many, active: 6, selected: 6, rows: 24, cols: 80},
		{name: "many_bottom", tabs: many, selected: 11, rows: 24, cols: 80},
		{name: "many_new_tab", tabs: many, selected: 12, rows: 24, cols: 80},
		{name: "short", tabs: many, selected: 5, rows: 9, cols: 80},
		{name: "shorter", tabs: many, selected: 5, rows: 7, cols: 80},
		{name: "tiny_rows", tabs: many, selected: 5, rows: 2, cols: 80},
		{name: "narrow", tabs: three, rows: 24, cols: 20},
		{name: "min_width", tabs: three, rows: 24, cols: 32},
		{name: "long_label", tabs: long, rows: 24, cols: 40},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			tm := &TabManager{tabs: test.tabs, activeIdx: test.active, commandIdx: test.selected}
			golden(t, "popup_"+test.name, tm.renderCommandPopup(test.rows, test.cols))
		})
	}
}
