//go:build !windows

package runtime

import (
	"syscall"
	"time"
)

// switchTabAndResume exits command mode and activates the selected tab.
func (tm *TabManager) switchTabAndResume(idx int) {
	tm.mu.Lock()
	if idx < 0 || idx >= len(tm.tabs) {
		tm.mu.Unlock()
		return
	}
	tm.commandMode = false
	tm.commandIdx = 0
	tm.activeIdx = idx
	tab := tm.tabs[idx]
	tab.statusMu.Lock()
	tab.bell = false
	tab.statusMu.Unlock()
	tm.needsRender = true
	tm.mu.Unlock()
}

// switchTab activates the tab at the given index.
func (tm *TabManager) switchTab(idx int) {
	tm.mu.Lock()
	if idx < 0 || idx >= len(tm.tabs) || idx == tm.activeIdx {
		tm.mu.Unlock()
		return
	}
	tm.activeIdx = idx
	clickedTab := tm.tabs[idx]
	clickedTab.statusMu.Lock()
	clickedTab.bell = false
	clickedTab.statusMu.Unlock()
	tm.needsRender = true
	tm.mu.Unlock()
}

func (tm *TabManager) handleTabBarMouseEvent(ev mouseEvent) bool {
	if !ev.press || ev.motion || ev.wheel || ev.button != 0 {
		return false
	}

	tm.mu.Lock()
	row := int(tm.rows)
	commandMode := tm.commandMode
	tabs := make([]*Tab, len(tm.tabs))
	copy(tabs, tm.tabs)
	tm.mu.Unlock()

	if ev.y != row {
		return false
	}

	idx := tabBarTabIndexAtColumn(tabs, ev.x)
	if idx < 0 {
		return false
	}

	if commandMode {
		tm.switchTabAndResume(idx)
	} else {
		tm.switchTab(idx)
	}

	return true
}

// cycleTab moves to the next tab, wrapping around.
func (tm *TabManager) cycleTab() {
	tm.mu.Lock()
	if len(tm.tabs) <= 1 {
		tm.mu.Unlock()
		return
	}
	next := (tm.activeIdx + 1) % len(tm.tabs)
	tm.activeIdx = next
	tm.needsRender = true
	tm.mu.Unlock()
}

// closeCurrentTab sends SIGHUP to the active tab's process.
func (tm *TabManager) closeCurrentTab() {
	tm.mu.Lock()
	if tm.activeIdx >= len(tm.tabs) {
		tm.mu.Unlock()
		return
	}
	tab := tm.tabs[tm.activeIdx]
	tm.mu.Unlock()

	if tab.cmd != nil && tab.cmd.Cmd.Process != nil && !tab.exited.Load() {
		_ = tab.cmd.Cmd.Process.Signal(syscall.SIGHUP)
	}
}

func (tm *TabManager) signalClose() {
	tm.closeOnce.Do(func() { close(tm.closeCh) })
}

// removeTab removes a dead tab and switches to an adjacent one.
func (tm *TabManager) removeTab(tab *Tab) {
	tm.mu.Lock()
	tm.lastCtrlCAt = time.Time{}
	idx := -1
	for i, t := range tm.tabs {
		if t == tab {
			idx = i
			break
		}
	}
	if idx < 0 {
		tm.mu.Unlock()
		return
	}
	tm.tabs = append(tm.tabs[:idx], tm.tabs[idx+1:]...)

	if len(tm.tabs) == 0 {
		// Closing the last tab (e.g. from the command popup or quit-confirm)
		// must also clear overlay state. Otherwise shouldExitWithoutTabs()
		// stays false and inputLoop() spins on the already-closed closeCh.
		tm.commandMode = false
		tm.quitConfirm = false
		tm.mu.Unlock()
		tm.signalClose()
		return
	}

	// Adjust active index
	if tm.activeIdx >= len(tm.tabs) {
		tm.activeIdx = len(tm.tabs) - 1
	}
	tm.needsRender = true
	tm.mu.Unlock()
}
