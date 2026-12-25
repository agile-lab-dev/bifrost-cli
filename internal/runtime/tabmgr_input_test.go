//go:build !windows

package runtime

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"
)

var errEndOfInput = errors.New("end of input")

// inputResult is what keyboard input can change.
type inputResult struct {
	commandMode, quitConfirm, scrollMode bool
	commandIdx, activeIdx, scrollOffset  int
	notice                               string
	toFirst, toSecond                    string // bytes each tab received
	chooserCalls                         int
}

// inputRun is two tabs, the first active, on an 80x24 terminal.
type inputRun struct {
	tm          *TabManager
	chooser     chooserCalls
	read        [2]func() string
	first, last *Tab
}

func newInputRun(t *testing.T) *inputRun {
	t.Helper()
	first, readFirst := pipeTab(t, "Codex")
	second, readSecond := pipeTab(t, "Pi")
	return &inputRun{
		tm: &TabManager{
			stdout: &strings.Builder{}, rows: 24, cols: 80, tabs: []*Tab{first, second}, closeCh: make(chan struct{}),
		},
		read: [2]func() string{readFirst, readSecond}, first: first, last: second,
	}
}

// feed runs inputLoop over reads, one per read of the terminal, until they run
// out. The chooser discards queued input, so the end is queued again after it.
func (r *inputRun) feed(t *testing.T, reads ...string) error {
	t.Helper()
	r.tm.stdinCh = make(chan stdinResult, len(reads)+1)
	for _, read := range reads {
		r.tm.stdinCh <- stdinResult{data: []byte(read)}
	}
	r.tm.stdinCh <- stdinResult{err: errEndOfInput}
	during := r.chooser.during
	r.chooser.during = func() {
		if during != nil {
			during()
		}
		r.tm.stdinCh <- stdinResult{err: errEndOfInput}
	}
	return r.tm.inputLoop(context.Background(), r.chooser.newTab, nil)
}

func (r *inputRun) result() inputResult {
	tm := r.tm
	return inputResult{
		commandMode: tm.commandMode, quitConfirm: tm.quitConfirm, scrollMode: tm.scrollMode,
		commandIdx: tm.commandIdx, activeIdx: tm.activeIdx, scrollOffset: tm.scrollOffset,
		notice: tm.noticeText, toFirst: r.read[0](), toSecond: r.read[1](), chooserCalls: len(r.chooser.seeds),
	}
}

// Mouse reports: a left click on the second tab's label, a click in the content,
// and the wheel.
const (
	clickSecondTab = "\x1b[<0;23;24M"
	click          = "\x1b[<0;5;5M"
	clickRelease   = "\x1b[<0;5;5m"
	wheelUp        = "\x1b[<64;5;5M"
	wheelDown      = "\x1b[<65;5;5M"
	wheelLeft      = "\x1b[<66;5;5M"
)

// reportMouse gives tab a screen on which the harness asked for mouse reports.
func reportMouse(t *testing.T, tab *Tab) {
	t.Helper()
	tab.vt = vtTab(t, "", 80, 23, "\x1b[?1000h\x1b[?1006h").vt
}

func TestInputLoop(t *testing.T) {
	t.Parallel()

	type setup func(*testing.T, *inputRun)
	wantsMouse := func(t *testing.T, r *inputRun) { reportMouse(t, r.first) }
	secondWantsMouse := func(t *testing.T, r *inputRun) { reportMouse(t, r.last) }
	history := func(t *testing.T, r *inputRun) {
		r.first.sb = scrollbackOf(t, "1", "2", "3", "4", "5", "6", "7", "8", "9", "10")
	}
	scrolled := func(t *testing.T, r *inputRun) {
		history(t, r)
		r.tm.scrollMode, r.tm.scrollOffset = true, 5
	}
	nearBottom := func(t *testing.T, r *inputRun) {
		scrolled(t, r)
		r.tm.scrollOffset = 2
	}
	failed := func(_ *testing.T, r *inputRun) {
		r.tm.noticeText, r.tm.noticeLevel, r.tm.noticeSticky = "boom", TabNoticeError, true
	}
	exited := func(_ *testing.T, r *inputRun) { r.first.exited.Store(true) }

	for _, test := range []struct {
		name  string
		reads []string
		setup []setup
		want  inputResult
	}{
		{name: "typing goes to the active tab", reads: []string{"ls", "\r", "é"}, want: inputResult{toFirst: "ls\ré"}},
		{name: "a sequence split across reads", reads: []string{"a\x1b[", "A"}, want: inputResult{toFirst: "a\x1b[A"}},
		{
			name: "a prefix split across reads", reads: []string{"\x1b[98;", "5u"},
			want: inputResult{commandMode: true},
		},
		{name: "terminal replies are dropped", reads: []string{"\x1b]11;rgb:0/0/0\x07\x1b[12;40R\x1b[?1;2cx"}, want: inputResult{toFirst: "x"}},
		{name: "ctrl+b enters tab mode", reads: []string{"a\x02b"}, want: inputResult{commandMode: true, toFirst: "a"}},
		{name: "ctrl+b twice resumes", reads: []string{"\x02\x02b"}, want: inputResult{toFirst: "b"}},
		{name: "ctrl+g twice resumes", reads: []string{"\x07\x07b"}, want: inputResult{toFirst: "b"}},
		{name: "encoded prefix resumes", reads: []string{"\x02\x1b[98;5ub"}, want: inputResult{toFirst: "b"}},
		{
			name: "arrows move in tab mode", reads: []string{"\x02\x1b[B\x1b[B\x1b[C\x1b[A\x1b[D"},
			want: inputResult{commandMode: true, commandIdx: 1},
		},
		{name: "command keys run in tab mode", reads: []string{"\x022x"}, want: inputResult{activeIdx: 1, toSecond: "x"}},
		{name: "encoded command keys run too", reads: []string{"\x02\x1b[50ux"}, want: inputResult{activeIdx: 1, toSecond: "x"}},
		{
			name: "other keys are swallowed in tab mode", reads: []string{"\x02z\x1b[5~\x1b[97;1:3u\x1b[200~"},
			want: inputResult{commandMode: true},
		},
		{name: "ctrl+2 switches", reads: []string{"\x1b[50;5ux"}, want: inputResult{activeIdx: 1, toSecond: "x"}},
		{name: "ctrl+2 leaves tab mode", reads: []string{"\x02\x1b[50;5ux"}, want: inputResult{activeIdx: 1, toSecond: "x"}},
		{name: "ctrl+tab cycles", reads: []string{"\x1b[9;5ux\x1b[9;5uy"}, want: inputResult{toFirst: "y", toSecond: "x"}},
		{name: "ctrl+tab leaves tab mode", reads: []string{"\x02\x1b[27;5;9~x"}, want: inputResult{activeIdx: 1, toSecond: "x"}},
		{name: "ctrl+shift+tab is forwarded", reads: []string{"\x1b[27;6;9~"}, want: inputResult{toFirst: "\x1b[27;6;9~"}},
		{
			name: "kitty keys are decoded", reads: []string{"\x1b[97u\x1b[97;1:3u\x1b[98;3u\x1b[9;2u\x1b[233u\x1b[0u"},
			want: inputResult{toFirst: "a\x1bb\x1b[Zé"},
		},
		{name: "ctrl+c is forwarded", reads: []string{"\x03"}, want: inputResult{toFirst: "\x03"}},
		{name: "encoded ctrl+c is forwarded", reads: []string{"\x1b[99;5u"}, want: inputResult{toFirst: "\x03"}},
		{name: "ctrl+c after typing is forwarded", reads: []string{"\x03a\x03"}, want: inputResult{toFirst: "\x03a\x03"}},
		{name: "ctrl+c after encoded typing is forwarded", reads: []string{"\x03\x1b[97u\x03"}, want: inputResult{toFirst: "\x03a\x03"}},
		{name: "second ctrl+c is kept back", reads: []string{"\x03", "\x03"}, want: inputResult{toFirst: "\x03"}},
		{name: "second encoded ctrl+c is kept back", reads: []string{"\x1b[99;5u\x1b[99;5u"}, want: inputResult{toFirst: "\x03"}},
		{name: "ctrl+c on an exited tab is kept back", reads: []string{"\x03\x1b[99;5u"}, setup: []setup{exited}, want: inputResult{}},
		{name: "escape clears an error", reads: []string{"\x1b", "x"}, setup: []setup{failed}, want: inputResult{commandMode: true}},
		{
			name: "encoded prefix clears an error", reads: []string{"\x02", "\x1b[98;5u"}, setup: []setup{failed},
			want: inputResult{commandMode: true},
		},
		{
			name: "raw prefix keeps an error", reads: []string{"\x02\x02"}, setup: []setup{failed},
			want: inputResult{commandMode: true, notice: "boom"},
		},
		{name: "clicking a tab switches", reads: []string{clickSecondTab, "x"}, want: inputResult{activeIdx: 1, toSecond: "x"}},
		{
			name: "clicking a tab resumes tab mode", reads: []string{"\x02" + clickSecondTab + "x"},
			want: inputResult{activeIdx: 1, toSecond: "x"},
		},
		{
			name: "clicking a tab leaves scrollback", reads: []string{clickSecondTab, "x"}, setup: []setup{scrolled},
			want: inputResult{activeIdx: 1, toSecond: "x"},
		},
		{
			name: "a tab click does not reach the new tab", reads: []string{clickSecondTab}, setup: []setup{secondWantsMouse},
			want: inputResult{activeIdx: 1},
		},
		{name: "clicks the harness did not ask for", reads: []string{click + clickRelease + "\x1b[M !!x"}, want: inputResult{toFirst: "x"}},
		{name: "clicks the harness asked for", reads: []string{click + clickRelease}, setup: []setup{wantsMouse}, want: inputResult{toFirst: click + clickRelease}},
		{name: "clicks in tab mode", reads: []string{"\x02" + click}, setup: []setup{wantsMouse}, want: inputResult{commandMode: true}},
		{
			name: "clicks in scrollback", reads: []string{click}, setup: []setup{wantsMouse, scrolled},
			want: inputResult{scrollMode: true, scrollOffset: 5},
		},
		{
			name: "wheel up opens scrollback", reads: []string{wheelUp}, setup: []setup{history},
			want: inputResult{scrollMode: true, scrollOffset: 3},
		},
		{
			name: "wheel down scrolls back", reads: []string{wheelDown}, setup: []setup{scrolled},
			want: inputResult{scrollMode: true, scrollOffset: 2},
		},
		{name: "wheel down leaving scrollback is kept back", reads: []string{wheelDown}, setup: []setup{wantsMouse, nearBottom}, want: inputResult{}},
		{
			name: "escape clears an error before scrollback", reads: []string{"\x1b"}, setup: []setup{scrolled, failed},
			want: inputResult{commandMode: true, scrollMode: true, scrollOffset: 5},
		},
		{name: "wheel down outside scrollback", reads: []string{wheelDown}, want: inputResult{}},
		{name: "other wheel directions", reads: []string{wheelLeft}, want: inputResult{}},
		{
			name: "other wheel directions in scrollback", reads: []string{wheelLeft}, setup: []setup{wantsMouse, scrolled},
			want: inputResult{scrollMode: true, scrollOffset: 5},
		},
		{name: "wheel the harness asked for", reads: []string{wheelUp}, setup: []setup{wantsMouse, history}, want: inputResult{toFirst: wheelUp}},
		{
			name: "scrollback takes the wheel from the harness", reads: []string{wheelUp}, setup: []setup{wantsMouse, scrolled},
			want: inputResult{scrollMode: true, scrollOffset: 8},
		},
		{name: "wheel in tab mode opens scrollback", reads: []string{"\x02" + wheelUp}, setup: []setup{history}, want: inputResult{scrollMode: true, scrollOffset: 3}},
		{
			name: "keys browse scrollback", reads: []string{"kk\x1b[5~j\x02\x1b[50;5uz"}, setup: []setup{scrolled},
			want: inputResult{scrollMode: true, scrollOffset: 9},
		},
		{name: "q leaves scrollback", reads: []string{"qx"}, setup: []setup{scrolled}, want: inputResult{toFirst: "x"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			r := newInputRun(t)
			for _, apply := range test.setup {
				apply(t, r)
			}
			if err := r.feed(t, test.reads...); !errors.Is(err, errEndOfInput) {
				t.Fatalf("inputLoop() = %v", err)
			}
			if got := r.result(); got != test.want {
				t.Errorf("got  %+v\nwant %+v", got, test.want)
			}
		})
	}
}

func TestInputLoopClosesTabOnDoubleCtrlC(t *testing.T) {
	t.Parallel()

	for _, keys := range []string{"\x03\x03", "\x1b[99;5u\x1b[99;5u"} {
		r := newInputRun(t)
		hungUp := attachProcess(t, r.first)
		if err := r.feed(t, keys); !errors.Is(err, errEndOfInput) {
			t.Fatalf("inputLoop() = %v", err)
		}
		if !hungUp() {
			t.Errorf("%q did not hang up the tab", keys)
		}
	}
}

// The tab bar is checked before the click can go to a harness that reads the mouse.
func TestInputLoopKeepsTabClicksFromHarness(t *testing.T) {
	t.Parallel()

	r := newInputRun(t)
	reportMouse(t, r.first)
	// The first tab's status mark moves the second label, so look for it.
	column := 1
	for column < 80 && tabBarTabIndexAtColumn(r.tm.tabs, column) != 1 {
		column++
	}
	if err := r.feed(t, fmt.Sprintf("\x1b[<0;%d;24M", column)); !errors.Is(err, errEndOfInput) {
		t.Fatal(err)
	}
	want := inputResult{activeIdx: 1}
	if got := r.result(); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestInputLoopRecordsTyping(t *testing.T) {
	t.Parallel()

	r := newInputRun(t)
	if err := r.feed(t, "\x01"); !errors.Is(err, errEndOfInput) {
		t.Fatal(err)
	}
	if r.first.lastUserInputAt.Load() != 0 {
		t.Error("a control key counted as typing")
	}
	if err := r.feed(t, "a"); !errors.Is(err, errEndOfInput) {
		t.Fatal(err)
	}
	if r.first.lastUserInputAt.Load() == 0 || r.last.lastUserInputAt.Load() != 0 {
		t.Error("typing was not recorded on the active tab")
	}
}

// Every way of reaching a command can end the loop with its error.
func TestInputLoopReturnsCommandErrors(t *testing.T) {
	t.Parallel()

	for name, keys := range map[string]string{
		"byte":             "\x02u",
		"encoded byte":     "\x02\x1b[117u",
		"encoded prefix":   "\x1b[98;5u",
		"through the loop": "\x02nx",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := newInputRun(t)
			r.tm.updateVersion = "v9.9.9"
			if name == "encoded prefix" {
				// At Home an encoded prefix acts as Escape and opens the chooser.
				r.tm.tabs, r.tm.commandMode = nil, true
			}
			r.chooser.err = ErrUpdateRequested
			if err := r.feed(t, keys, "typed later"); !errors.Is(err, ErrUpdateRequested) {
				t.Errorf("inputLoop() = %v", err)
			}
		})
	}
}

// Input typed before the chooser closes belongs to the chooser.
func TestInputLoopDiscardsQueuedInputForChooser(t *testing.T) {
	t.Parallel()

	r := newInputRun(t)
	if err := r.feed(t, "\x02n", "meant for the chooser"); !errors.Is(err, errEndOfInput) {
		t.Fatal(err)
	}
	want := inputResult{chooserCalls: 1}
	if got := r.result(); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestInputLoopHome(t *testing.T) {
	t.Parallel()

	var out strings.Builder
	tm := &TabManager{stdout: &out, rows: 24, cols: 80, commandMode: true, closeCh: make(chan struct{})}
	r := &inputRun{tm: tm}
	if err := r.feed(t, "\x03"); !errors.Is(err, errEndOfInput) {
		t.Fatal(err)
	}
	if !tm.quitConfirm || !strings.Contains(out.String(), "Quit Bifrost?") {
		t.Errorf("quit confirm = %t, output = %q", tm.quitConfirm, out.String())
	}
}

func TestInputLoopEnds(t *testing.T) {
	t.Parallel()

	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	broken := make(chan stdinResult, 2)
	broken <- stdinResult{data: []byte("\x1b[1")}
	broken <- stdinResult{err: io.ErrUnexpectedEOF}
	tab := []*Tab{{label: "Codex"}}
	for name, test := range map[string]struct {
		tm   *TabManager
		ctx  context.Context
		want error
	}{
		"no tabs":    {tm: &TabManager{}, ctx: context.Background()},
		"cancelled":  {tm: &TabManager{tabs: tab}, ctx: cancelled, want: context.Canceled},
		"read error": {tm: &TabManager{tabs: tab, stdinCh: broken}, ctx: context.Background(), want: io.ErrUnexpectedEOF},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if err := test.tm.inputLoop(test.ctx, nil, nil); !errors.Is(err, test.want) {
				t.Errorf("inputLoop() = %v, want %v", err, test.want)
			}
		})
	}
}

// The loop ends when the last tab's process exits while it waits for input.
func TestInputLoopEndsWithLastTab(t *testing.T) {
	t.Parallel()

	tab := &Tab{label: "Codex"}
	tm := &TabManager{tabs: []*Tab{tab}, stdinCh: make(chan stdinResult), closeCh: make(chan struct{})}
	done := make(chan error)
	go func() { done <- tm.inputLoop(context.Background(), nil, nil) }()
	tm.removeTab(tab)
	if err := <-done; err != nil {
		t.Errorf("inputLoop() = %v", err)
	}
}

// Nor does it wait for the rest of a key sequence.
func TestInputLoopEndsWithLastTabMidSequence(t *testing.T) {
	t.Parallel()

	tab := &Tab{label: "Codex"}
	tm := &TabManager{tabs: []*Tab{tab}, stdinCh: make(chan stdinResult), closeCh: make(chan struct{})}
	done := make(chan error, 1)
	go func() { done <- tm.inputLoop(context.Background(), nil, nil) }()
	tm.stdinCh <- stdinResult{data: []byte("\x1b[")} // unbuffered: the loop has it
	tm.removeTab(tab)
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("inputLoop() = %v", err)
		}
	case <-time.After(failsafe):
		t.Fatal("inputLoop() still running")
	}
}
