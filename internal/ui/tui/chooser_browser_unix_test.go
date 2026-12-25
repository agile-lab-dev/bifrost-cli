//go:build !windows

package tui

import (
	"bufio"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// stubBrowser puts an opener on PATH that reports the URL it is given. opened
// waits for the next one.
func stubBrowser(t *testing.T) (opened func(*testing.T) string) {
	t.Helper()
	dir := t.TempDir()
	fifo := filepath.Join(dir, "urls")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"open", "xdg-open"} {
		script := "#!/bin/sh\nprintf '%s\\n' \"$1\" > '" + fifo + "'\n"
		if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir)
	// Held open both ways, so no opener waits for a reader and none is missed.
	pipe, err := os.OpenFile(fifo, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	urls, done := make(chan string, 16), make(chan struct{})
	go func() {
		defer close(done)
		lines := bufio.NewScanner(pipe)
		for lines.Scan() && lines.Text() != "" {
			urls <- lines.Text()
		}
	}()
	t.Cleanup(func() {
		_, _ = pipe.WriteString("\n") // ends the reader
		<-done
		_ = pipe.Close()
	})
	return func(t *testing.T) string {
		t.Helper()
		select {
		case url := <-urls:
			return url
		case <-time.After(30 * time.Second): // only ends a test that would hang
			t.Fatal("no browser was opened")
			return ""
		}
	}
}

func TestChooserOpensBrowser(t *testing.T) {
	opened := stubBrowser(t)
	for _, test := range []struct {
		name   string
		setup  chooserSetup
		key    string
		action summaryAction
		url    string
		notice string
	}{
		{name: "dashboard key", key: "d", url: "https://gw.example", notice: "info: opened bifrost dashboard"},
		{name: "docs key", key: "r", url: docsURL, notice: "info: opened docs"},
		{name: "issues key", key: "i", url: issuesURL, notice: "info: opened GitHub issues"},
		{name: "repo key", key: "s", url: repoURL, notice: "info: opened GitHub repo"},
		{name: "f1 on the key entry", setup: inVirtualKey, key: "f1", url: "https://gw.example", notice: "info: opened bifrost dashboard"},
		{name: "dashboard row", action: summaryActionDashboard, url: "https://gw.example", notice: "info: opened bifrost dashboard"},
		{name: "docs row", action: summaryActionDocs, url: docsURL, notice: "info: opened docs"},
		{name: "issues row", action: summaryActionIssues, url: issuesURL, notice: "info: opened GitHub issues"},
		{name: "repo row", action: summaryActionRepo, url: repoURL, notice: "info: opened GitHub repo"},
	} {
		t.Run(test.name, func(t *testing.T) {
			c := newTestChooser()
			if test.setup != nil {
				test.setup(c)
			}
			// The URL is the one in the field, without surrounding space.
			c.baseInput.SetValue(" https://gw.example ")
			want := c.state(nil)
			want.notices = test.notice
			var next tea.Model
			var cmd tea.Cmd
			if test.key != "" {
				next, cmd = c.Update(keyMsg(test.key))
			} else {
				next, cmd = c.performSummaryAction(test.action)
			}
			c.chooserModel = next.(chooserModel)
			if got := c.state(cmd); got != want {
				t.Errorf("got  %+v\nwant %+v", got, want)
			}
			if got := opened(t); got != test.url {
				t.Errorf("opened %q, want %q", got, test.url)
			}
		})
	}
}
