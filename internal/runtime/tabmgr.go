//go:build !windows

package runtime

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/maximhq/vt10x"
	"golang.org/x/term"
)

// ErrQuit is returned by RunTabbed when the user quits the chooser
// without creating any tabs.
var ErrQuit = errors.New("user quit")

// ErrBackToTabs is returned by the newTabFn when the user presses Ctrl+B to
// dismiss the chooser and return to tab command mode.
var ErrBackToTabs = errors.New("back to tabs")

// ErrUpdateRequested is returned by RunTabbed when the user presses U in
// tab command mode to trigger a self-update and re-exec.
var ErrUpdateRequested = errors.New("update requested")

const pendingTabLabel = "Bifrost"

// Tab represents a single CLI session running in a PTY.
type Tab struct {
	id               int
	label            string
	spec             LaunchSpec
	ptmx             *os.File
	cmd              *PreparedCmd
	exited           atomic.Bool
	exitErr          error
	startedAt        time.Time
	vt               vt10x.Terminal // virtual terminal emulator for this tab's screen state
	normalizer       vtStreamNormalizer
	statusMu         sync.RWMutex // guards bell, screenHash, lastScreenChange, prevScreenChange
	bell             bool         // set when BEL received on inactive tab, cleared on switch
	cursorShape      atomic.Int32 // DECSCUSR value (0=default, 1-6 per spec)
	cursorVisible    atomic.Bool  // last cursor visibility from raw PTY (\x1b[?25h/l)
	cursorSavedX     atomic.Int32 // cursor X captured when child sends \x1b[?25h
	cursorSavedY     atomic.Int32 // cursor Y captured when child sends \x1b[?25h
	cursorSavedValid atomic.Bool  // true once we've captured a cursor-show position
	screenHash       uint64       // latest visible VT screen fingerprint
	lastScreenChange time.Time
	prevScreenChange time.Time
	lastUserInputAt  atomic.Int64
	bellState        belParserState
	sb               *scrollback // history of evicted VT rows; fed by vt10x.WithOnScrollUp
}

// NewTabFunc is called when the user requests a new tab or reopens the
// chooser for the active tab. It should present any UI needed (e.g. the
// harness chooser) and return the launch spec. Return a nil spec to cancel.
// When seed is non-nil, the chooser should use it to prefill the current tab.
// stdinReader provides keyboard input; when nil the callback should read os.Stdin.
// tabBarLine returns the current tab bar content for embedding in the chooser view.
type NewTabFunc func(ctx context.Context, notify func(level TabNoticeLevel, message string), tabBarLine func() string, stdinReader io.Reader, seed *LaunchSpec) (*LaunchSpec, error)

// TabManager multiplexes multiple CLI sessions. Each session runs in its own PTY,
// with a virtual terminal emulator capturing output. A 30fps render loop composites
// the active tab's screen content with the tab bar into atomic frames.
type TabManager struct {
	stdin   *os.File // terminal in raw mode, handed back while the chooser runs
	stdout  io.Writer
	stderr  io.Writer
	version string

	mu           sync.Mutex
	outputMu     sync.Mutex
	tabs         []*Tab
	activeIdx    int
	nextID       int
	rows         uint16
	cols         uint16
	paused       bool // true while chooser overlay is active
	commandMode  bool // true while the tab-mode overlay owns the terminal
	commandIdx   int  // selected row in the tab command overlay; len(tabs) is "new tab"
	scrollMode   bool // true while the active tab's scrollback view is frozen for browsing
	scrollOffset int  // lines scrolled up from the bottom of the (scrollback ++ live grid) stream
	needsRender  bool // set by readPTY/switchTab/resize, cleared by renderFrame
	lastCtrlCAt  time.Time
	hostVTMode   vt10x.ModeFlag
	noticeText   string
	noticeLevel  TabNoticeLevel
	noticeUntil  time.Time
	noticeSticky bool
	quitConfirm  bool

	closeCh     chan struct{} // closed when all tabs are gone
	closeOnce   sync.Once
	stdinCh     chan stdinResult
	stdinPaused atomic.Bool // true while chooser owns os.Stdin
	stdinPollFd *os.File    // dup'd non-blocking stdin for the reader goroutine

	cursorTraceMu sync.Mutex
	cursorTrace   io.WriteCloser

	updateVersion string // non-empty when an update is available
}

// RunTabbed enters the tabbed multiplexer. It starts with a tab bar,
// immediately opens the chooser via newTabFn for the first tab, then enters
// the main event loop. Returns ErrQuit if the user quits the initial chooser
// without creating any tabs.
func RunTabbed(ctx context.Context, stdout, stderr io.Writer, version string, updateVersion string, newTabFn NewTabFunc) error {
	return runTabbed(ctx, inputTerminal{file: os.Stdin, path: "/dev/tty"}, stdout, stderr, version, updateVersion, newTabFn)
}

// inputTerminal is the terminal RunTabbed reads keys from.
type inputTerminal struct {
	file *os.File // put into raw mode
	path string   // opened again, non-blocking, by the key reader
}

// runTabbed is RunTabbed on the given input terminal.
func runTabbed(ctx context.Context, input inputTerminal, stdout, stderr io.Writer, version, updateVersion string, newTabFn NewTabFunc) error {
	tm := &TabManager{
		stdin:         input.file,
		stdout:        stdout,
		stderr:        stderr,
		version:       version,
		updateVersion: updateVersion,
		closeCh:       make(chan struct{}),
	}

	// Get terminal size
	if c, r, err := term.GetSize(int(os.Stdout.Fd())); err == nil {
		tm.cols, tm.rows = normalizeTerminalSize(c, r)
	} else {
		tm.cols, tm.rows = normalizeTerminalSize(80, 24)
	}

	tm.initCursorTrace()
	defer tm.closeCursorTrace()

	// Enter raw mode so the home screen and tab mode render cleanly.
	oldState, err := term.MakeRaw(int(tm.stdin.Fd()))
	if err != nil {
		// Can't go raw — fall back: open chooser directly, then single-session
		spec, err := newTabFn(ctx, tm.emitNotice, nil, nil, nil)
		if err != nil {
			return err
		}
		if spec == nil {
			return ErrQuit
		}
		return RunInteractive(ctx, stdout, stderr, *spec)
	}
	defer func() { _ = term.Restore(int(tm.stdin.Fd()), oldState) }()

	defer func() {
		tm.resetHostInputModes()
		tm.writeString("\x1b[2J\x1b[H")
	}()

	// Draw the tab bar so the user starts in tabbed mode immediately.
	tm.drawTabBar()

	// Start the frame render loop.
	go tm.renderLoop()
	defer tm.signalClose()

	// Open the chooser within the tab content area.
	if err := tm.openNewTab(ctx, newTabFn, oldState); err != nil {
		return err
	}

	// If the user quit the chooser without creating a tab, exit
	if tm.shouldExitWithoutTabs() {
		return ErrQuit
	}

	// Handle SIGWINCH (terminal resize)
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGWINCH)
	defer signal.Stop(sigCh)
	go func() {
		for {
			select {
			case <-sigCh:
				tm.handleResize()
			case <-tm.closeCh:
				return
			}
		}
	}()

	// Open a separate non-blocking fd to the controlling terminal for the
	// reader goroutine. We can't use syscall.Dup because dup'd fds share
	// file status flags — SetNonblock would also make os.Stdin non-blocking.
	// Opening /dev/tty creates an independent file description, so its
	// O_NONBLOCK flag is separate from stdin's. This lets Go's runtime
	// poller register the fd, making SetReadDeadline work — which lets
	// openNewTab interrupt a blocked Read so the goroutine yields the
	// terminal to the chooser.
	tm.stdinPollFd, err = os.OpenFile(input.path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return fmt.Errorf("open %s: %w", input.path, err)
	}
	defer func() { _ = tm.stdinPollFd.Close() }()

	tm.stdinCh = make(chan stdinResult, 1)
	go func() {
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
	}()

	// Main input loop
	return tm.inputLoop(ctx, newTabFn, oldState)
}
