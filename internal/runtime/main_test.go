package runtime

import (
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/maximhq/bifrost/cli/internal/testenv"
)

// TestMain keeps the tests away from the caller's environment and home.
// Copied to helperName, the test binary stands in for bifrost as a token helper.
func TestMain(m *testing.M) {
	if filepath.Base(os.Args[0]) == helperName {
		os.Exit(runTokenHelper(os.Args[1:]))
	}
	// Under nohup the tests' children would inherit an ignored SIGHUP, which tabs
	// send to close them. A handled signal is reset to its default in a child.
	if signal.Ignored(syscall.SIGHUP) {
		signal.Notify(make(chan os.Signal, 1), syscall.SIGHUP)
	}
	testenv.Main(m)
}
