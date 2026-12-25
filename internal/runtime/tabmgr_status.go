//go:build !windows

package runtime

import (
	"encoding/binary"
	"hash/fnv"
	"strings"
	"time"

	"github.com/maximhq/vt10x"
)

func (tm *TabManager) emitNotice(level TabNoticeLevel, message string) {
	message = strings.TrimSpace(message)
	if message == "" {
		return
	}

	tm.mu.Lock()
	tm.noticeText = message
	tm.noticeLevel = level
	tm.noticeSticky = level == TabNoticeError
	if level == TabNoticeError {
		tm.noticeUntil = time.Now().Add(8 * time.Second)
		tm.commandMode = true
	} else {
		tm.noticeUntil = time.Now().Add(3 * time.Second)
	}
	tm.needsRender = true
	hasTabs := len(tm.tabs) > 0
	tm.mu.Unlock()

	if !hasTabs {
		tm.drawTabBar()
	}
}

func (tm *TabManager) clearNotice() bool {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	if tm.noticeText == "" {
		return false
	}
	tm.noticeText = ""
	tm.noticeLevel = TabNoticeInfo
	tm.noticeUntil = time.Time{}
	tm.noticeSticky = false
	tm.needsRender = true
	return true
}

func (tm *TabManager) hasStickyErrorNotice() bool {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	return tm.noticeText != "" && tm.noticeSticky && tm.noticeLevel == TabNoticeError
}

func (tm *TabManager) clearStickyErrorOnEscape(token []byte) bool {
	if b, ok := decodeCommandByte(token); !ok || b != 0x1b {
		return false
	}
	if !tm.hasStickyErrorNotice() {
		return false
	}
	tm.clearNoticeAndStayInCommandMode()
	return true
}

func (tm *TabManager) clearNoticeAndStayInCommandMode() {
	hadNotice := tm.clearNotice()
	if tm.hasTabs() {
		tm.enterCommandMode()
		return
	}
	if hadNotice {
		tm.drawTabBar()
	}
}

func (tm *TabManager) clearNoticeAndResume() {
	hadNotice := tm.clearNotice()
	if tm.hasTabs() {
		tm.exitCommandMode()
		return
	}
	if hadNotice {
		tm.drawTabBar()
	}
}

func (tm *TabManager) expireNoticeIfNeeded() {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	if tm.noticeText == "" || tm.noticeSticky || tm.noticeUntil.IsZero() || time.Now().Before(tm.noticeUntil) {
		return
	}
	tm.noticeText = ""
	tm.noticeLevel = TabNoticeInfo
	tm.noticeUntil = time.Time{}
	tm.needsRender = true
}

const (
	tabProgressWindow            = 1500 * time.Millisecond
	tabProgressConsistencyWindow = 3 * time.Second
	tabStartingWindow            = 5 * time.Second
	tabCtrlCExitWindow           = 1500 * time.Millisecond
	tabTypingWindow              = time.Second
)

// buildTabBarString returns the styled tab bar content (one row of ANSI-styled
// text) without any cursor positioning. Used by both renderFrame and drawTabBar.
// tabStatusEmoji returns a status indicator emoji for the given tab.
// Priority: ⏳ startup > 🔔 notification > 🧠 progress > ✅ idle/ready.
// The tab's VT lock must NOT be held by the caller.
func tabStatusEmoji(tab *Tab) string {
	now := time.Now()

	if tab.exited.Load() || tab.vt == nil {
		return ""
	}
	if !tab.startedAt.IsZero() && now.Sub(tab.startedAt) < tabStartingWindow {
		return "⏳"
	}
	tab.statusMu.RLock()
	bell := tab.bell
	tab.statusMu.RUnlock()
	if bell {
		return "🔔"
	}
	if tabHasRecentScreenProgress(tab, now) && !tabHasRecentUserInput(tab, now) {
		return "🧠"
	}
	return "✅"
}

func noteTabScreenChange(tab *Tab, now time.Time) bool {
	if tab == nil || tab.vt == nil {
		return false
	}

	hash := hashVTScreen(tab.vt)
	tab.statusMu.Lock()
	defer tab.statusMu.Unlock()
	if hash == tab.screenHash {
		return false
	}

	if tab.screenHash != 0 {
		tab.prevScreenChange = tab.lastScreenChange
	}
	tab.screenHash = hash
	tab.lastScreenChange = now
	return true
}

func tabHasRecentScreenProgress(tab *Tab, now time.Time) bool {
	if tab == nil {
		return false
	}
	tab.statusMu.RLock()
	defer tab.statusMu.RUnlock()
	if tab.lastScreenChange.IsZero() || tab.prevScreenChange.IsZero() {
		return false
	}
	return now.Sub(tab.lastScreenChange) <= tabProgressWindow &&
		now.Sub(tab.prevScreenChange) <= tabProgressConsistencyWindow
}

func noteTabUserInput(tab *Tab, now time.Time) {
	if tab == nil {
		return
	}
	tab.lastUserInputAt.Store(now.UnixNano())
}

func tabHasRecentUserInput(tab *Tab, now time.Time) bool {
	if tab == nil {
		return false
	}

	last := tab.lastUserInputAt.Load()
	if last == 0 {
		return false
	}

	return now.Sub(time.Unix(0, last)) <= tabTypingWindow
}

func hashVTScreen(vt vt10x.Terminal) uint64 {
	if vt == nil {
		return 0
	}

	vt.Lock()
	defer vt.Unlock()

	h := fnv.New64a()
	cols, rows := vt.Size()
	cursor := vt.Cursor()
	cursorVisible := vt.CursorVisible()

	var buf [8]byte
	writeInt := func(v int64) {
		binary.LittleEndian.PutUint64(buf[:], uint64(v)) //nolint:gosec // G115: only the bit pattern is hashed
		_, _ = h.Write(buf[:])
	}

	writeInt(int64(cols))
	writeInt(int64(rows))
	writeInt(int64(cursor.X))
	writeInt(int64(cursor.Y))
	if cursorVisible {
		_, _ = h.Write([]byte{1})
	} else {
		_, _ = h.Write([]byte{0})
	}

	for y := 0; y < rows; y++ {
		for x := 0; x < cols; x++ {
			g := vt.Cell(x, y)
			writeInt(int64(g.Char))
			writeInt(int64(g.FG))
			writeInt(int64(g.BG))
			writeInt(int64(g.Mode))
		}
	}

	return h.Sum64()
}
