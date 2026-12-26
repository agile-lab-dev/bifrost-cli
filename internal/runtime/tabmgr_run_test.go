//go:build !windows

package runtime

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/creack/pty"
	"golang.org/x/term"

	"github.com/maximhq/bifrost/cli/internal/harness"
)

// failsafe only ends a test that would otherwise hang.
const failsafe = 30 * time.Second

// hostScreen collects what the tab manager writes to the terminal.
type hostScreen struct {
	mu    sync.Mutex
	buf   bytes.Buffer
	wrote chan struct{}
}

func (s *hostScreen) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.buf.Write(p)
	select {
	case s.wrote <- struct{}{}:
	default:
	}
	return len(p), nil
}

func (s *hostScreen) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.String()
}

// waitFor blocks until text appears after the first from bytes, and returns the
// length of the output up to there.
func (s *hostScreen) waitFor(t *testing.T, from int, text string) int {
	t.Helper()
	deadline := time.After(failsafe)
	for {
		if i := strings.Index(s.String()[from:], text); i >= 0 {
			return from + i + len(text)
		}
		select {
		case <-s.wrote:
		case <-deadline:
			t.Fatalf("no %q in %q", text, s.String()[from:])
		}
	}
}

// tabbedRun is runTabbed on a pseudo-terminal: keys are typed into it, and the
// chooser is answered by choose.
type tabbedRun struct {
	t      *testing.T
	ctx    context.Context
	keys   *os.File // the user's side of the terminal
	input  inputTerminal
	cooked *term.State
	screen *hostScreen
	errOut bytes.Buffer
	done   chan error

	choose []NewTabFunc // answers in order; once exhausted the chooser is cancelled
	chosen int
}

func newTabbedRun(t *testing.T) *tabbedRun {
	t.Helper()
	t.Setenv("TMUX", "")
	t.Setenv("TERM_PROGRAM", "")
	keys, terminal, err := pty.Open()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = keys.Close()
		_ = terminal.Close()
	})
	cooked, err := term.GetState(int(terminal.Fd()))
	if err != nil {
		t.Fatal(err)
	}
	// Cancelling kills the agents the test left running.
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	return &tabbedRun{
		t: t, ctx: ctx, keys: keys, input: inputTerminal{file: terminal, path: terminal.Name()}, cooked: cooked,
		screen: &hostScreen{wrote: make(chan struct{}, 1)}, done: make(chan error, 1),
	}
}

func (r *tabbedRun) start(updateVersion string) {
	newTab := func(ctx context.Context, notify func(TabNoticeLevel, string), tabBarLine func() string, stdin io.Reader, seed *LaunchSpec) (*LaunchSpec, error) {
		r.chosen++
		if len(r.choose) == 0 {
			return nil, nil
		}
		answer := r.choose[0]
		r.choose = r.choose[1:]
		return answer(ctx, notify, tabBarLine, stdin, seed)
	}
	go func() {
		r.done <- runTabbed(r.ctx, r.input, r.screen, &r.errOut, "1.2.3", updateVersion, newTab)
	}()
}

func (r *tabbedRun) wait() error {
	r.t.Helper()
	select {
	case err := <-r.done:
		return err
	case <-time.After(failsafe):
		r.t.Fatalf("still running; screen %q", r.screen.String())
		return nil
	}
}

func (r *tabbedRun) typeKeys(keys string) {
	r.t.Helper()
	if _, err := r.keys.WriteString(keys); err != nil {
		r.t.Fatal(err)
	}
}

func (r *tabbedRun) raw() bool {
	r.t.Helper()
	state, err := term.GetState(int(r.input.file.Fd()))
	if err != nil {
		r.t.Fatal(err)
	}
	return *state != *r.cooked
}

// renderStopped waits for the render loop to end.
func (r *tabbedRun) renderStopped() {
	r.t.Helper()
	deadline := time.Now().Add(failsafe)
	buf := make([]byte, 1<<20)
	for strings.Contains(string(buf[:goruntime.Stack(buf, true)]), "(*TabManager).renderLoop") {
		if time.Now().After(deadline) {
			r.t.Fatal("render loop still running")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// restored checks that the terminal was left as it was found, with nothing drawing on it.
func (r *tabbedRun) restored() {
	r.t.Helper()
	r.renderStopped()
	if r.raw() {
		r.t.Error("terminal left in raw mode")
	}
	want := hostKeyboardResetSequence() + hostCursorResetSequence()
	if got := r.screen.String(); !strings.HasSuffix(got, "\x1b[2J\x1b[H") || !strings.Contains(got, want) {
		r.t.Errorf("host modes not reset: %q", got)
	}
}

// stubAgent is a launch of a script that reports its terminal size and echoes
// each line typed into it.
func stubAgent(t *testing.T) LaunchSpec {
	t.Helper()
	path := filepath.Join(t.TempDir(), "agent")
	script := "#!/bin/sh\necho SIZE $(stty size)\nwhile read -r line; do echo \"got:$line\"; done\n"
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return LaunchSpec{
		Harness: harness.Harness{ID: "stub", Label: "Stub", Binary: path, BaseURLEnv: "STUB_URL", APIKeyEnv: "STUB_KEY"},
		BaseURL: "http://localhost:1",
	}
}

func answer(spec *LaunchSpec, err error) NewTabFunc {
	return func(context.Context, func(TabNoticeLevel, string), func() string, io.Reader, *LaunchSpec) (*LaunchSpec, error) {
		return spec, err
	}
}

// hostSize is the size the tab manager takes for the terminal it draws on.
func hostSize() (cols, rows uint16) {
	if c, r, err := term.GetSize(int(os.Stdout.Fd())); err == nil {
		return normalizeTerminalSize(c, r)
	}
	return normalizeTerminalSize(80, 24)
}

// The tests below set the environment, so they do not run in parallel.

func TestRunTabbedSession(t *testing.T) {
	r := newTabbedRun(t)
	trace := filepath.Join(t.TempDir(), "trace.log")
	t.Setenv("BIFROST_CLAUDE_CURSOR_TRACE", trace)
	spec := stubAgent(t)
	r.choose = []NewTabFunc{func(_ context.Context, notify func(TabNoticeLevel, string), tabBarLine func() string, stdin io.Reader, seed *LaunchSpec) (*LaunchSpec, error) {
		if notify == nil || tabBarLine == nil || !strings.Contains(tabBarLine(), "Bifrost CLI") || stdin != nil || seed != nil {
			t.Error("chooser arguments differ")
		}
		// The chooser gets the terminal in the mode it was found in.
		if r.raw() {
			t.Error("chooser ran with the terminal in raw mode")
		}
		return &spec, nil
	}}
	r.start("")

	cols, rows := hostSize()
	r.screen.waitFor(t, 0, fmt.Sprintf("SIZE %d %d", rows-1, cols))
	if !r.raw() {
		t.Error("session ran with the terminal not in raw mode")
	}
	r.typeKeys("hello\r")
	mark := r.screen.waitFor(t, 0, "got:hello")
	r.typeKeys("\x02")
	r.screen.waitFor(t, mark, "+ New tab")
	r.typeKeys("x") // closing the last tab ends the run

	if err := r.wait(); err != nil {
		t.Fatalf("runTabbed() = %v", err)
	}
	if r.chosen != 1 {
		t.Errorf("chooser calls = %d", r.chosen)
	}
	out := r.screen.String()
	for _, want := range []string{"v1.2.3", "1:Stub", fmt.Sprintf("\x1b[%d;1H", rows)} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q", want)
		}
	}
	r.restored()
	if data, err := os.ReadFile(trace); err != nil || !strings.Contains(string(data), "cursor_trace_enabled") {
		t.Errorf("trace = %q, %v", data, err)
	}
}

func TestRunTabbedSecondTabAndUpdate(t *testing.T) {
	r := newTabbedRun(t)
	spec := stubAgent(t)
	worktree := spec
	worktree.Worktree = "feature"
	r.choose = []NewTabFunc{answer(&spec, nil), answer(&worktree, nil)}
	r.start("v2.0.0")

	mark := r.screen.waitFor(t, 0, "SIZE ")
	r.typeKeys("\x02")
	mark = r.screen.waitFor(t, mark, "+ New tab")
	r.typeKeys("n")
	mark = r.screen.waitFor(t, mark, "2:Stub:feature")
	// The reader hands the keyboard back once the chooser returns.
	r.typeKeys("\x1b[49;5u")
	r.typeKeys("first\r")
	r.screen.waitFor(t, mark, "got:first")
	r.typeKeys("\x02u")

	if err := r.wait(); !errors.Is(err, ErrUpdateRequested) {
		t.Fatalf("runTabbed() = %v", err)
	}
	if r.chosen != 2 {
		t.Errorf("chooser calls = %d", r.chosen)
	}
	r.restored()
}

func TestRunTabbedQuit(t *testing.T) {
	r := newTabbedRun(t)
	r.start("")
	if err := r.wait(); !errors.Is(err, ErrQuit) {
		t.Fatalf("runTabbed() = %v", err)
	}
	r.restored()
}

func TestRunTabbedReturnsInitialUpdateRequest(t *testing.T) {
	r := newTabbedRun(t)
	r.choose = []NewTabFunc{answer(nil, ErrUpdateRequested)}
	r.start("v2.0.0")
	if err := r.wait(); !errors.Is(err, ErrUpdateRequested) {
		t.Fatalf("runTabbed() = %v", err)
	}
	r.restored()
}

// A failed first chooser leaves the user at Home, from where Escape opens it again.
func TestRunTabbedHomeAfterChooserError(t *testing.T) {
	r := newTabbedRun(t)
	r.choose = []NewTabFunc{answer(nil, errors.New("boom"))}
	r.start("")

	mark := r.screen.waitFor(t, 0, "error: boom")
	r.typeKeys("\x1b")
	r.screen.waitFor(t, mark, "n:new")
	r.typeKeys("\x1b")

	if err := r.wait(); err != nil {
		t.Fatalf("runTabbed() = %v", err)
	}
	if r.chosen != 2 {
		t.Errorf("chooser calls = %d", r.chosen)
	}
	r.restored()
}

func TestRunTabbedStopsWhenCancelled(t *testing.T) {
	r := newTabbedRun(t)
	ctx, cancel := context.WithCancel(context.Background())
	r.ctx = ctx
	t.Cleanup(cancel)
	r.choose = []NewTabFunc{answer(nil, errors.New("boom"))}
	r.start("")

	r.screen.waitFor(t, 0, "error: boom")
	cancel()

	if err := r.wait(); !errors.Is(err, context.Canceled) {
		t.Fatalf("runTabbed() = %v", err)
	}
	r.restored()
}

func TestRunTabbedWithoutTerminalToReopen(t *testing.T) {
	r := newTabbedRun(t)
	spec := stubAgent(t)
	r.choose = []NewTabFunc{answer(&spec, nil)}
	r.input.path = filepath.Join(t.TempDir(), "gone")
	r.start("")

	err := r.wait()
	if !errors.Is(err, os.ErrNotExist) || !strings.HasPrefix(err.Error(), "open "+r.input.path+": ") {
		t.Fatalf("runTabbed() = %v", err)
	}
	if r.raw() {
		t.Error("terminal left in raw mode")
	}
}

// Without a terminal to put in raw mode there are no tabs: one chooser, one session.
func TestRunTabbedWithoutRawMode(t *testing.T) {
	null, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = null.Close() })
	broken := errors.New("chooser broke")
	// A launch that fails before it reaches the terminal.
	spec := stubAgent(t)
	spec.Harness.PreLaunch = func(string, string, string, harness.PriceLookup) ([]string, func(), error) { return nil, nil, broken }

	for _, test := range []struct {
		name   string
		spec   *LaunchSpec
		err    error
		want   error
		prefix string
	}{
		{name: "chooser error", err: broken, want: broken},
		{name: "quit", want: ErrQuit},
		{name: "launch", spec: &spec, want: broken, prefix: "pre-launch Stub: "},
	} {
		t.Run(test.name, func(t *testing.T) {
			var out bytes.Buffer
			calls := 0
			err := runTabbed(context.Background(), inputTerminal{file: null}, &out, io.Discard, "1.2.3", "",
				func(_ context.Context, notify func(TabNoticeLevel, string), tabBarLine func() string, stdin io.Reader, seed *LaunchSpec) (*LaunchSpec, error) {
					calls++
					if notify == nil || tabBarLine != nil || stdin != nil || seed != nil {
						t.Error("chooser arguments differ")
					}
					return test.spec, test.err
				})
			if !errors.Is(err, test.want) || !strings.HasPrefix(err.Error(), test.prefix) {
				t.Errorf("runTabbed() = %v, want %v", err, test.want)
			}
			if calls != 1 || out.Len() != 0 {
				t.Errorf("chooser calls = %d, output = %q", calls, out.String())
			}
		})
	}
}
