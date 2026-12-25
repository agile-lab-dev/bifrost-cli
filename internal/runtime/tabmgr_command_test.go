//go:build !windows

package runtime

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
)

// keyResult is what one command key can change.
type keyResult struct {
	commandMode, quitConfirm, scrollMode, closed bool
	commandIdx, activeIdx                        int
	notice                                       string
	chooser                                      string // "", "new" or "edit <tab>"
}

// TestHandleCommandKeyTable gives every command key to a manager in tab mode
// with two tabs, the second active and selected, or at Home without tabs.
func TestHandleCommandKeyTable(t *testing.T) {
	t.Parallel()

	type setup func(*TabManager)
	home := func(tm *TabManager) { tm.tabs, tm.activeIdx, tm.commandIdx = nil, 0, 0 }
	failed := func(tm *TabManager) {
		tm.noticeText, tm.noticeLevel, tm.noticeSticky = "boom", TabNoticeError, true
	}
	informed := func(tm *TabManager) { tm.noticeText = "hello" }
	confirming := func(tm *TabManager) { tm.quitConfirm = true }
	selected := func(index int) setup { return func(tm *TabManager) { tm.commandIdx = index } }

	// Each case edits the unchanged result: tab mode on the second tab.
	same := func(*keyResult) {}
	resumed := func(r *keyResult) { r.commandMode, r.commandIdx = false, 0 }
	chooser := func(r *keyResult) { r.chooser, r.commandMode = "new", false }
	moved := func(index int) func(*keyResult) { return func(r *keyResult) { r.commandIdx = index } }
	switched := func(index int) func(*keyResult) {
		return func(r *keyResult) { resumed(r); r.activeIdx = index }
	}
	atHome := func(change func(*keyResult)) func(*keyResult) {
		return func(r *keyResult) {
			r.commandIdx, r.activeIdx = 0, 0
			change(r)
		}
	}

	type test struct {
		name  string
		keys  string
		setup []setup
		want  func(*keyResult)
	}
	tests := []test{
		{"ctrl+c with tabs", "\x03", nil, same},
		{"ctrl+c asks to quit", "\x03", []setup{home}, atHome(func(r *keyResult) { r.quitConfirm = true })},
		{"ctrl+c confirms quit", "\x03", []setup{home, confirming}, atHome(func(r *keyResult) { r.quitConfirm, r.closed = true, true })},
		{"space resumes", " ", nil, resumed},
		{"space clears a notice and resumes", " ", []setup{informed}, func(r *keyResult) { resumed(r); r.notice = "" }},
		{"space clears an error only", " ", []setup{failed}, func(r *keyResult) { r.notice = "" }},
		{"space at home clears a notice", " ", []setup{home, informed}, atHome(func(r *keyResult) { r.notice = "" })},
		{"space at home", " ", []setup{home}, atHome(same)},
		{"escape clears an error only", "\x1b", []setup{failed}, func(r *keyResult) { r.notice = "" }},
		{"prefix keeps an error", "\x02\x07", []setup{failed}, func(r *keyResult) { r.notice = "boom" }},
		{"escape resumes", "\x1b", nil, resumed},
		{"ctrl+b resumes", "\x02", nil, resumed},
		{"ctrl+g resumes", "\x07", nil, resumed},
		{"escape cancels quit", "\x1b", []setup{home, confirming}, atHome(same)},
		{"ctrl+b cancels quit", "\x02", []setup{home, confirming}, atHome(same)},
		{"ctrl+g cancels quit", "\x07", []setup{home, confirming}, atHome(same)},
		{"prefix cancels quit despite an error", "\x02\x07", []setup{home, confirming, failed}, atHome(func(r *keyResult) { r.notice = "boom" })},
		{"escape at home opens the chooser", "\x1b", []setup{home}, atHome(chooser)},
		{"prefix at home stays", "\x02\x07", []setup{home}, atHome(same)},
		{"enter at home opens the chooser", "\r", []setup{home}, atHome(chooser)},
		{"newline at home opens the chooser", "\n", []setup{home}, atHome(chooser)},
		{"enter on the new-tab row", "\r", []setup{selected(2)}, func(r *keyResult) { r.chooser, r.commandMode, r.commandIdx = "new", false, 2 }},
		{"enter on a tab", "\r", []setup{selected(0)}, switched(0)},
		{"newline above the list", "\n", []setup{selected(-3)}, switched(0)},
		{"enter waits on an error", "\r\n", []setup{failed}, func(r *keyResult) { r.notice = "boom" }},
		{"1", "1", nil, switched(0)},
		{"2", "2", nil, switched(1)},
		{"out of range digits", "390", nil, same},
		{"n", "n", nil, func(r *keyResult) { r.chooser, r.commandMode = "new", false }},
		{"N", "N", nil, func(r *keyResult) { r.chooser, r.commandMode = "new", false }},
		{"e", "e", nil, func(r *keyResult) { r.chooser, r.commandMode = "edit Pi", false }},
		{"E", "E", nil, func(r *keyResult) { r.chooser, r.commandMode = "edit Pi", false }},
		{"scroll", "[", nil, func(r *keyResult) { r.commandMode, r.scrollMode = false, true }},
		{"unbound", "zq", nil, same},
		{"already up to date", "u", nil, func(r *keyResult) { r.notice = "already up to date" }},
		{"already up to date, shifted", "U", nil, func(r *keyResult) { r.notice = "already up to date" }},
	}
	for _, key := range "ljLJ\t" {
		tests = append(tests,
			test{"down " + string(key), string(key), nil, moved(2)},
			test{"down wraps " + string(key), string(key), []setup{selected(2)}, moved(0)})
	}
	for _, key := range "hkpHKP" {
		tests = append(tests,
			test{"up " + string(key), string(key), nil, moved(0)},
			test{"up wraps " + string(key), string(key), []setup{selected(0)}, moved(2)})
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			// Each key of the case starts from the same setup.
			for _, key := range []byte(test.keys) {
				first, _ := pipeTab(t, "Codex")
				second, _ := pipeTab(t, "Pi")
				tm := &TabManager{
					stdout: &strings.Builder{}, rows: 12, cols: 80, closeCh: make(chan struct{}),
					tabs: []*Tab{first, second}, activeIdx: 1, commandIdx: 1, commandMode: true,
				}
				for _, apply := range test.setup {
					apply(tm)
				}
				want := keyResult{commandMode: true, commandIdx: 1, activeIdx: 1, notice: tm.noticeText}
				test.want(&want)

				calls := &chooserCalls{}
				if err := tm.handleCommandKey(context.Background(), calls.newTab, nil, key); err != nil {
					t.Fatalf("key %q: %v", key, err)
				}
				got := keyResult{
					commandMode: tm.commandMode, quitConfirm: tm.quitConfirm, scrollMode: tm.scrollMode,
					closed: isClosed(tm.closeCh), commandIdx: tm.commandIdx, activeIdx: tm.activeIdx, notice: tm.noticeText,
				}
				for _, seed := range calls.seeds {
					got.chooser += "new"
					if seed != nil {
						got.chooser = "edit " + seed.Model
					}
				}
				if got != want {
					t.Errorf("key %q: got %+v, want %+v", key, got, want)
				}
			}
		})
	}
}

// The redraws each key does at Home, where no render loop would repaint it.
func TestHandleCommandKeyRedrawsHome(t *testing.T) {
	t.Parallel()

	const clearScreen = "\x1b[2J\x1b[H"
	overlay := func(m *TabManager) {
		m.writeString(clearScreen)
		m.drawHomeOverlay()
		m.drawTabBar()
	}
	for _, test := range []struct {
		name    string
		key     byte
		confirm bool
		notice  string
		draw    func(*TabManager)
	}{
		{name: "ask to quit", key: 0x03, draw: overlay},
		{name: "cancel quit", key: 0x1b, confirm: true, draw: overlay},
		{name: "cancel quit with prefix", key: prefix, confirm: true, draw: overlay},
		{name: "prefix", key: tmuxSafePrefix, draw: (*TabManager).drawTabBar},
		{name: "clear notice", key: ' ', notice: "hello", draw: (*TabManager).drawTabBar},
		{name: "nothing to clear", key: ' ', draw: func(*TabManager) {}},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			var out strings.Builder
			tm := &TabManager{
				stdout: &out, rows: 12, cols: 60, commandMode: true, closeCh: make(chan struct{}),
				quitConfirm: test.confirm, noticeText: test.notice,
			}
			if err := tm.handleCommandKey(context.Background(), nil, nil, test.key); err != nil {
				t.Fatal(err)
			}
			if want := drawn(tm, test.draw); out.String() != want {
				t.Errorf("output = %q, want %q", out.String(), want)
			}
		})
	}
}

func TestHandleCommandKeyClosesActiveTab(t *testing.T) {
	t.Parallel()

	for _, key := range []byte("xXwW") {
		first, _ := pipeTab(t, "Codex")
		second, _ := pipeTab(t, "Pi")
		firstHungUp, secondHungUp := attachProcess(t, first), attachProcess(t, second)
		tm := &TabManager{stdout: &strings.Builder{}, rows: 12, cols: 80, tabs: []*Tab{first, second}, activeIdx: 1, commandMode: true}
		if err := tm.handleCommandKey(context.Background(), nil, nil, key); err != nil {
			t.Fatal(err)
		}
		if !secondHungUp() || firstHungUp() {
			t.Errorf("%q did not hang up only the active tab", key)
		}
		if !tm.commandMode || len(tm.tabs) != 2 {
			t.Errorf("%q: command mode = %t, tabs = %d", key, tm.commandMode, len(tm.tabs))
		}
	}
}

// Moving the selection repaints the popup at once.
func TestHandleCommandKeyRepaintsSelection(t *testing.T) {
	t.Parallel()

	for _, key := range []byte("jk") {
		var out strings.Builder
		tm := &TabManager{
			stdout: &out, rows: 12, cols: 40, commandMode: true, activeIdx: 0,
			tabs: []*Tab{vtTab(t, "Codex", 40, 11, ""), vtTab(t, "Pi", 40, 11, "")},
		}
		if err := tm.handleCommandKey(context.Background(), nil, nil, key); err != nil {
			t.Fatal(err)
		}
		if popup := tm.renderCommandPopup(12, 40); !strings.Contains(out.String(), popup) {
			t.Errorf("%q: frame %q lacks the popup %q", key, out.String(), popup)
		}
	}
}

func TestHandleCommandKeyReturnsChooserUpdateRequest(t *testing.T) {
	t.Parallel()

	for _, key := range []byte{'n', 'e', '\r', 0x1b, 'u'} {
		tab, _ := pipeTab(t, "Codex")
		tabs := []*Tab{tab}
		commandIdx := 1
		if key == 'e' {
			commandIdx = 0
		}
		if key == 0x1b {
			tabs, commandIdx = nil, 0
		}
		tm := &TabManager{
			stdout: &strings.Builder{}, rows: 12, cols: 80, tabs: tabs, commandIdx: commandIdx,
			commandMode: true, updateVersion: "v9.9.9",
		}
		calls := &chooserCalls{err: ErrUpdateRequested}
		err := tm.handleCommandKey(context.Background(), calls.newTab, nil, key)
		if !errors.Is(err, ErrUpdateRequested) {
			t.Errorf("%q: error = %v", key, err)
		}
		if wantCalls := key != 'u'; (len(calls.seeds) == 1) != wantCalls {
			t.Errorf("%q: chooser calls = %d", key, len(calls.seeds))
		}
		if !slices.Equal(tm.tabs, tabs) {
			t.Errorf("%q: tabs changed", key)
		}
	}
}
