//go:build !windows

package runtime

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"syscall"
	"time"

	"golang.org/x/term"
)

// openNewTab pauses PTY rendering, restores the terminal, runs the chooser,
// then resumes the multiplexer with the new tab.
func (tm *TabManager) openNewTab(ctx context.Context, newTabFn NewTabFunc, termState *term.State) error {
	if newTabFn == nil {
		return nil
	}

	pendingTab, prevActive := tm.addPendingTab()
	spec, err := tm.runChooser(ctx, newTabFn, termState, nil)

	if err != nil || spec == nil {
		// Cancelled — remove the placeholder tab and resume the previous session.
		activeTab := tm.removePendingTab(pendingTab, prevActive)

		if errors.Is(err, ErrUpdateRequested) {
			return err
		}

		// Ctrl+B → enter command mode so the user lands on the tab bar.
		if errors.Is(err, ErrBackToTabs) {
			tm.enterCommandMode()
			return nil
		}
		if err != nil {
			tm.emitNotice(TabNoticeError, err.Error())
		}

		if activeTab != nil {
			tm.mu.Lock()
			tm.needsRender = true
			tm.mu.Unlock()
		} else {
			tm.drawTabBar()
		}
		return nil
	}

	activeTab := tm.removePendingTab(pendingTab, prevActive)
	_ = activeTab

	// Add the new tab
	if err := tm.addTab(ctx, *spec); err != nil {
		tm.emitNotice(TabNoticeError, fmt.Sprintf("new tab failed: %v", err))
		if activeTab != nil {
			tm.mu.Lock()
			tm.needsRender = true
			tm.mu.Unlock()
		} else {
			tm.drawTabBar()
		}
		return nil
	}

	// Resume — always exit command mode so the new tab renders.
	tm.mu.Lock()
	tm.paused = false
	tm.commandMode = false
	tm.needsRender = true
	tm.mu.Unlock()
	return nil
}

func (tm *TabManager) openCurrentTabChooser(ctx context.Context, newTabFn NewTabFunc, termState *term.State) error {
	if newTabFn == nil {
		return nil
	}

	currentTab, current, ok := tm.activeTabSeed()
	if !ok {
		return nil
	}

	tm.mu.Lock()
	tm.paused = true
	tm.commandMode = false
	tm.needsRender = true
	tm.mu.Unlock()

	spec, err := tm.runChooser(ctx, newTabFn, termState, &current)
	if err != nil || spec == nil {
		if errors.Is(err, ErrUpdateRequested) {
			return err
		}
		tm.mu.Lock()
		tm.paused = false
		tm.needsRender = true
		tm.mu.Unlock()

		if errors.Is(err, ErrBackToTabs) {
			tm.enterCommandMode()
			return nil
		}
		if err != nil {
			tm.emitNotice(TabNoticeError, err.Error())
		}
		return nil
	}

	if err := tm.replaceTab(ctx, currentTab, *spec); err != nil {
		tm.mu.Lock()
		tm.paused = false
		tm.needsRender = true
		tm.mu.Unlock()
		tm.emitNotice(TabNoticeError, fmt.Sprintf("tab relaunch failed: %v", err))
		return nil
	}

	tm.mu.Lock()
	tm.paused = false
	tm.commandMode = false
	tm.needsRender = true
	tm.mu.Unlock()
	return nil
}

func (tm *TabManager) activeTabSeed() (*Tab, LaunchSpec, bool) {
	tm.mu.Lock()
	defer tm.mu.Unlock()

	if tm.activeIdx < 0 || tm.activeIdx >= len(tm.tabs) {
		return nil, LaunchSpec{}, false
	}
	tab := tm.tabs[tm.activeIdx]
	return tab, tab.spec, true
}

func (tm *TabManager) replaceTab(ctx context.Context, target *Tab, spec LaunchSpec) error {
	newTab, err := tm.createTab(ctx, spec)
	if err != nil {
		return err
	}

	var oldTab *Tab
	tm.mu.Lock()
	replaceIdx := -1
	for i, tab := range tm.tabs {
		if tab == target {
			replaceIdx = i
			break
		}
	}
	if replaceIdx >= 0 {
		oldTab = tm.tabs[replaceIdx]
		tm.tabs[replaceIdx] = newTab
		tm.activeIdx = replaceIdx
	} else {
		tm.tabs = append(tm.tabs, newTab)
		tm.activeIdx = len(tm.tabs) - 1
	}
	tm.needsRender = true
	tm.mu.Unlock()

	tm.startTab(newTab)

	if oldTab != nil && oldTab.cmd != nil && oldTab.cmd.Cmd.Process != nil && !oldTab.exited.Load() {
		_ = oldTab.cmd.Cmd.Process.Signal(syscall.SIGHUP)
	}

	return nil
}

func (tm *TabManager) runChooser(ctx context.Context, newTabFn NewTabFunc, termState *term.State, seed *LaunchSpec) (*LaunchSpec, error) {
	fullscreenChooser := prefersFullscreenChooser()

	// Clear screen for the chooser. On most terminals, show the tab bar
	// above the chooser; Apple Terminal gets a full-screen render.
	tm.resetHostInputModes()
	tm.writeString("\x1b[2J\x1b[H")
	if !fullscreenChooser {
		tm.drawTabBar()
	}
	if termState != nil {
		_ = term.Restore(int(tm.stdin.Fd()), termState)
	}

	// Pause the stdinCh goroutine so Bubble Tea can own os.Stdin exclusively.
	// SetReadDeadline on the separate non-blocking fd forces the blocked Read
	// to return immediately, so the goroutine enters its sleep loop without
	// eating the user's next keystroke.
	tm.stdinPaused.Store(true)
	if tm.stdinPollFd != nil {
		_ = tm.stdinPollFd.SetReadDeadline(time.Now())
	}
	time.Sleep(20 * time.Millisecond) // let goroutine wake and enter sleep loop
	for {
		select {
		case <-tm.stdinCh:
		default:
			goto drained
		}
	}
drained:

	spec, err := newTabFn(ctx, tm.emitNotice, tm.buildTabBarString, nil, seed)

	if tm.stdinPollFd != nil {
		_ = tm.stdinPollFd.SetReadDeadline(time.Time{})
	}
	tm.stdinPaused.Store(false)

	if termState != nil {
		_, _ = term.MakeRaw(int(tm.stdin.Fd()))
	}
	tm.writeString("\x1b[r\x1b[?6l")

	return spec, err
}

func prefersFullscreenChooser() bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv("TERM_PROGRAM")), "Apple_Terminal")
}
