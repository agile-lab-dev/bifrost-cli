//go:build !windows

package runtime

import (
	"context"
	"io"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/creack/pty"
)

// ttyCaseEnv selects what TestTTYChild does.
const ttyCaseEnv = "TEST_TTY_CASE"

func TestTTYPathNamesTheTerminalDevice(t *testing.T) {
	t.Parallel()

	keys, terminal, err := pty.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = keys.Close() }()
	defer func() { _ = terminal.Close() }()

	path := ttyPath(terminal)
	if path != terminal.Name() {
		t.Fatalf("ttyPath() = %q, want %q", path, terminal.Name())
	}
	reader, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = reader.Close() }()
	if err := reader.SetReadDeadline(time.Now().Add(50 * time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if _, err := reader.Read(make([]byte, 1)); !os.IsTimeout(err) || time.Since(start) < 50*time.Millisecond {
		t.Fatalf("idle Read returned %v after %v", err, time.Since(start))
	}
}

func TestTTYPathWithoutATerminal(t *testing.T) {
	t.Parallel()

	null, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = null.Close() }()
	pipe, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = pipe.Close() }()
	defer func() { _ = writer.Close() }()

	if path := ttyPath(null, pipe); path != "/dev/tty" {
		t.Fatalf("ttyPath() = %q, want /dev/tty", path)
	}
}

// The tests below run TestTTYChild in a process whose controlling terminal is a
// pseudo-terminal, as bifrost's is.

func TestTTYPathSkipsDevTTY(t *testing.T) { runTTYChild(t, "lookup", "") }

func TestSessionIdlesAndRelaysKeys(t *testing.T) { runTTYChild(t, "session", "hello\r") }

func TestTabbedSessionIdles(t *testing.T) { runTTYChild(t, "tabbed", "") }

func runTTYChild(t *testing.T, name, keys string) {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestTTYChild$", "-test.v")
	cmd.Env = append(os.Environ(), ttyCaseEnv+"="+name)
	terminal, err := pty.Start(cmd)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = terminal.Close() }()
	if _, err := terminal.WriteString(keys); err != nil {
		t.Fatal(err)
	}
	output, _ := io.ReadAll(terminal) // ends with an error once the child exits
	if err := cmd.Wait(); err != nil {
		t.Fatalf("child: %v\n%q", err, output)
	}
	if keys != "" && !strings.Contains(string(output), "got:hello") {
		t.Fatalf("keys did not reach the agent: %q", output)
	}
}

func TestTTYChild(t *testing.T) {
	switch os.Getenv(ttyCaseEnv) {
	case "lookup":
		devTTY, err := os.Open("/dev/tty")
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = devTTY.Close() }()
		if path := ttyPath(devTTY, os.Stdout); path == "/dev/tty" {
			t.Fatal("ttyPath() = /dev/tty, want the stdout device")
		}
	case "session":
		defer assertIdle(t, cpuTime(t))
		cmd := exec.Command("sh", "-c", "read -r line; echo got:$line; sleep 1")
		if err := runWithPTY(context.Background(), os.Stdout, cmd); err != nil {
			t.Fatal(err)
		}
	case "tabbed":
		spec := stubAgent(t)
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		defer assertIdle(t, cpuTime(t))
		if err := RunTabbed(ctx, os.Stdout, os.Stderr, "1.2.3", "", answer(&spec, nil)); ctx.Err() == nil {
			t.Fatalf("RunTabbed() = %v before the timeout", err)
		}
	default:
		t.Skip("run by the tests above")
	}
}

func cpuTime(t *testing.T) time.Duration {
	t.Helper()
	var usage syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &usage); err != nil {
		t.Fatal(err)
	}
	return time.Duration(usage.Utime.Nano() + usage.Stime.Nano())
}

// assertIdle fails if about a second of waiting cost much CPU time.
func assertIdle(t *testing.T, before time.Duration) {
	t.Helper()
	if used := cpuTime(t) - before; used > 400*time.Millisecond {
		t.Fatalf("used %v of CPU while idle", used)
	}
}
