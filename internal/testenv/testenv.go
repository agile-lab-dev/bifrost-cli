// Package testenv keeps tests away from the caller's environment and home directory.
// Only test files import it.
package testenv

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Main runs m under a temporary home, without the caller's variables that change
// Bifrost or harness configuration. Call it from TestMain.
func Main(m *testing.M) {
	home, err := os.MkdirTemp("", "bifrost-test-home-")
	if err == nil {
		err = isolate(home)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "testenv:", err)
		os.Exit(1)
	}
	code := m.Run()
	_ = os.RemoveAll(home)
	os.Exit(code)
}

// isolate clears the caller's configuration variables and sets home.
func isolate(home string) error {
	var errs []error
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		switch {
		case strings.HasPrefix(name, "BIFROST_"), strings.HasPrefix(name, "OPENCODE_CONFIG"),
			name == "CODEX_HOME", name == "XDG_CONFIG_HOME", name == "CLAUDE_CONFIG_DIR",
			name == "PI_CODING_AGENT_DIR", name == "ZDOTDIR":
			errs = append(errs, os.Unsetenv(name))
		}
	}
	errs = append(errs, os.Setenv("HOME", home), os.Setenv("USERPROFILE", home), os.Setenv("APPDATA", appData(home)))
	return errors.Join(errs...)
}

// SetHome points the home directory at home, on every OS, for the rest of the test.
func SetHome(t testing.TB, home string) {
	t.Helper()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("APPDATA", appData(home))
}

// appData is where Windows keeps per-user configuration below home.
func appData(home string) string {
	return filepath.Join(home, "AppData", "Roaming")
}
