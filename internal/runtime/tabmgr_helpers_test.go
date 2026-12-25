//go:build !windows

package runtime

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"syscall"
	"testing"

	"github.com/maximhq/vt10x"
)

// pipeTab is a tab whose keyboard input goes to a pipe. forwarded closes it and
// returns everything the tab manager wrote to the tab.
func pipeTab(t *testing.T, label string) (tab *Tab, forwarded func() string) {
	t.Helper()
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = read.Close()
		_ = write.Close()
	})
	return &Tab{label: label, ptmx: write, spec: LaunchSpec{Model: label}}, func() string {
		t.Helper()
		_ = write.Close()
		data, err := io.ReadAll(read)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
}

// attachProcess gives tab a running process. hungUp ends it and reports whether
// it had received SIGHUP.
func attachProcess(t *testing.T, tab *Tab) (hungUp func() bool) {
	t.Helper()
	cmd := exec.Command("cat")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	tab.cmd = &PreparedCmd{Cmd: cmd}
	waited := false
	hungUp = func() bool {
		t.Helper()
		waited = true
		_ = stdin.Close() // without a signal cat exits cleanly
		var exit *exec.ExitError
		if err := cmd.Wait(); !errors.As(err, &exit) {
			if err != nil {
				t.Fatal(err)
			}
			return false
		}
		status, ok := exit.Sys().(syscall.WaitStatus)
		return ok && status.Signal() == syscall.SIGHUP
	}
	t.Cleanup(func() {
		if !waited {
			hungUp()
		}
	})
	return hungUp
}

// vtTab is a tab showing what output leaves on a cols by rows terminal.
func vtTab(t *testing.T, label string, cols, rows int, output string) *Tab {
	t.Helper()
	tab := &Tab{label: label, vt: vt10x.New(vt10x.WithSize(cols, rows), vt10x.WithWriter(io.Discard))}
	if _, err := tab.vt.Write([]byte(output)); err != nil {
		t.Fatal(err)
	}
	return tab
}

// scrollbackOf returns a scrollback holding lines, oldest first.
func scrollbackOf(t *testing.T, lines ...string) *scrollback {
	t.Helper()
	sb := newScrollback(defaultScrollbackCap)
	for _, line := range lines {
		row := make([]vt10x.Glyph, len(line))
		for i, r := range line {
			row[i] = vt10x.Glyph{Char: r, FG: vt10x.DefaultFG, BG: vt10x.DefaultBG}
		}
		sb.push([][]vt10x.Glyph{row}, false)
	}
	return sb
}

// chooserCalls is a NewTabFunc that records the seed of each call and then
// answers with a nil spec and err.
type chooserCalls struct {
	seeds  []*LaunchSpec
	err    error
	during func()
}

func (c *chooserCalls) newTab(_ context.Context, _ func(TabNoticeLevel, string), _ func() string, _ io.Reader, seed *LaunchSpec) (*LaunchSpec, error) {
	c.seeds = append(c.seeds, seed)
	if c.during != nil {
		c.during()
	}
	return nil, c.err
}

func isClosed(ch chan struct{}) bool {
	select {
	case <-ch:
		return true
	default:
		return false
	}
}

// drawn returns what draw writes on a manager set up like tm.
func drawn(tm *TabManager, draw func(*TabManager)) string {
	var out bytes.Buffer
	draw(&TabManager{
		stdout: &out, version: tm.version, updateVersion: tm.updateVersion, rows: tm.rows, cols: tm.cols,
		tabs: tm.tabs, activeIdx: tm.activeIdx, commandMode: tm.commandMode, commandIdx: tm.commandIdx,
		quitConfirm: tm.quitConfirm, noticeText: tm.noticeText, noticeLevel: tm.noticeLevel,
	})
	return out.String()
}
