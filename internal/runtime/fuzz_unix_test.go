//go:build !windows

package runtime

import (
	"bytes"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode"

	"github.com/maximhq/vt10x"
)

// FuzzCursorScanners compares the cursor scanners with a plain search for the
// sequences they look for.
func FuzzCursorScanners(f *testing.F) {
	for _, seed := range streamSeeds {
		f.Add([]byte(seed))
	}
	f.Add([]byte("\x1b[?25h\x1b[6 q\x1b[?25l\x1b[9 q\x1b[?25"))
	f.Add([]byte("\x1b[2 q\x1b[?25h\x1b[6 q\x1b[?25h")) // the last of each wins
	shapes := regexp.MustCompile(`\x1b\[([0-6]) q`)
	f.Fuzz(func(t *testing.T, data []byte) {
		show := bytes.LastIndex(data, []byte("\x1b[?25h"))
		hide := bytes.LastIndex(data, []byte("\x1b[?25l"))
		visible := int32(-1)
		if show > hide {
			visible = 1
		} else if hide > show {
			visible = 0
		}
		if got := extractCursorVisible(data); got != visible {
			t.Errorf("extractCursorVisible(%q) = %d, want %d", data, got, visible)
		}
		if got := lastCursorShowIndex(data); got != show {
			t.Errorf("lastCursorShowIndex(%q) = %d, want %d", data, got, show)
		}
		shape := int32(-1)
		if found := shapes.FindAllSubmatch(data, -1); found != nil {
			shape = int32(found[len(found)-1][1][0] - '0')
		}
		if got := extractCursorShape(data); got != shape {
			t.Errorf("extractCursorShape(%q) = %d, want %d", data, got, shape)
		}
	})
}

const (
	pipelineCols, pipelineRows = 20, 5
	pipelineScrollback         = 8
)

// pipeline is what a tab does with PTY output: normalize, emulate, keep history.
type pipeline struct {
	normalizer vtStreamNormalizer
	term       vt10x.Terminal
	history    *scrollback
}

func newPipeline() *pipeline {
	p := &pipeline{history: newScrollback(pipelineScrollback)}
	p.term = vt10x.New(
		vt10x.WithSize(pipelineCols, pipelineRows),
		vt10x.WithOnScrollUp(func(rows [][]vt10x.Glyph, altScreen bool) { p.history.push(rows, altScreen) }),
	)
	return p
}

func (p *pipeline) read(data []byte) {
	if out := p.normalizer.Normalize(data); len(out) > 0 {
		_, _ = p.term.Write(out)
	}
}

// grid returns the screen as rows of glyphs.
func (p *pipeline) grid() [][]vt10x.Glyph {
	p.term.Lock()
	defer p.term.Unlock()
	return snapshotLiveGrid(p.term, pipelineCols, pipelineRows)
}

// FuzzPipeline checks that the screen and the history do not depend on how the
// output is cut into reads, that the history stays in bounds and that every
// scroll position renders.
func FuzzPipeline(f *testing.F) {
	for _, seed := range streamSeeds {
		f.Add([]byte(seed), []byte{})
		f.Add([]byte(seed), []byte{1, 1, 1, 0, 2, 3, 5, 8, 13})
	}
	f.Fuzz(func(t *testing.T, data, sizes []byte) {
		atOnce, inReads := newPipeline(), newPipeline()
		atOnce.read(slices.Clone(data))
		cut(data, sizes, inReads.read)

		grid, history := atOnce.grid(), atOnce.history.snapshotTail(pipelineScrollback+1)
		if got := inReads.grid(); !slices.EqualFunc(got, grid, rowsEqual) {
			t.Errorf("%q in reads of %v: screen differs from the one fed at once", data, sizes)
		}
		if got := inReads.history.snapshotTail(pipelineScrollback + 1); !slices.EqualFunc(got, history, rowsEqual) {
			t.Errorf("%q in reads of %v: history differs from the one fed at once", data, sizes)
		}
		atOnce.term.Lock()
		cursor, mode := atOnce.term.Cursor(), atOnce.term.Mode()
		atOnce.term.Unlock()
		inReads.term.Lock()
		if inReads.term.Cursor() != cursor || inReads.term.Mode() != mode {
			t.Errorf("%q in reads of %v: cursor or mode differs", data, sizes)
		}
		inReads.term.Unlock()

		if len(history) > pipelineScrollback {
			t.Errorf("history holds %d rows, cap %d", len(history), pipelineScrollback)
		}
		for i, row := range history {
			if len(row) != pipelineCols {
				t.Errorf("history row %d is %d cells wide", i, len(row))
			}
			if i > 0 && isBlankRow(row) && rowsEqual(history[i-1], row) {
				t.Errorf("%q: history rows %d and %d are the same blank row", data, i-1, i)
			}
		}
		for offset := 0; offset <= len(history); offset++ {
			checkView(t, history, grid, pipelineCols, pipelineRows, offset)
		}
	})
}

// sgr matches the only escape sequence a scrollback view holds.
var sgr = regexp.MustCompile(`\x1b\[[0-9;]*m`)

// viewRow is what a row shows in cols columns: padded, or clipped with "…" when
// a cell that is not padding does not fit.
func viewRow(row []vt10x.Glyph, cols int) string {
	text, end := make([]rune, 0, len(row)), 0
	for i, g := range row {
		if g.Char == 0 {
			g.Char = ' '
		}
		text = append(text, g.Char)
		if g != (vt10x.Glyph{Char: ' ', FG: vt10x.DefaultFG, BG: vt10x.DefaultBG}) {
			end = i + 1
		}
	}
	if end > cols {
		if cols == 0 {
			return ""
		}
		return string(text[:cols-1]) + "…"
	}
	for len(text) < cols {
		text = append(text, ' ')
	}
	return string(text[:cols])
}

// checkView compares a scrollback view with the window of history and screen at
// offset lines above the bottom.
func checkView(t *testing.T, history, live [][]vt10x.Glyph, cols, height, offset int) {
	t.Helper()
	view := composeScrollbackView(history, live, cols, height, offset)
	if !strings.HasSuffix(view, "\x1b[0m") {
		t.Errorf("view %q does not end with a reset", view)
	}
	text := sgr.ReplaceAllString(view, "")
	if strings.ContainsRune(text, 0x1b) {
		t.Errorf("view %q holds a sequence that is not SGR", view)
	}
	stream := slices.Concat(history, live)
	stream = stream[:len(stream)-min(max(offset, 0), max(len(stream)-height, 0))]
	stream = stream[max(len(stream)-height, 0):]
	want := make([]string, height)
	for y := range want {
		var row []vt10x.Glyph
		if i := y - (height - len(stream)); i >= 0 {
			row = stream[i]
		}
		want[y] = viewRow(row, cols)
	}
	if got := strings.Split(text, "\r\n"); !slices.Equal(got, want) {
		t.Errorf("view of %d+%d rows, %d×%d at %d = %q, want %q", len(history), len(live), cols, height, offset, got, want)
	}
}

// fuzzRows builds a row of glyphs from each line of text, styled by its runes.
// Control characters become NUL: a VT grid holds no ESC, CR or LF.
func fuzzRows(text string) [][]vt10x.Glyph {
	var rows [][]vt10x.Glyph
	for line := range strings.SplitSeq(text, "\n") {
		var row []vt10x.Glyph
		for _, r := range line {
			g := vt10x.Glyph{Char: r, FG: vt10x.DefaultFG, BG: vt10x.DefaultBG}
			if unicode.IsControl(r) {
				g.Char = 0
			}
			if r%2 == 1 {
				g.FG, g.Mode = vt10x.Color(r%300), int16(r%64)
			}
			if r%5 == 0 {
				g.BG = vt10x.Color(r % 300)
			}
			row = append(row, g)
		}
		rows = append(rows, row)
	}
	return rows
}

// FuzzComposeScrollbackView checks that a view shows the right window of rows,
// each cols wide, whatever the offset.
func FuzzComposeScrollbackView(f *testing.F) {
	f.Add("one\ntwo\nthree", "live\n\nlast", uint8(5), uint8(3), 0)
	f.Add("a row wider than the view", "58:2::255:0:0", uint8(4), uint8(2), 1)
	f.Add("", "x", uint8(0), uint8(9), -1)
	f.Add("trailing     \nspaces", "é…界", uint8(8), uint8(1), 100)
	f.Add("one\ntwo\nthree\nfour", "live\nlast", uint8(5), uint8(1), 1) // scrolled part of the way
	f.Fuzz(func(t *testing.T, history, live string, cols, height uint8, offset int) {
		// The renderer asks for at least one row and no negative width.
		checkView(t, fuzzRows(history), fuzzRows(live), int(cols)%80, int(height)%40+1, offset)
	})
}
