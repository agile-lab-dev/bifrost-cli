package testenv

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// StubAgent puts only an agent that prints version on PATH.
func StubAgent(t testing.TB, binary, version string) {
	t.Helper()
	dir := t.TempDir()
	name, script := binary, "#!/bin/sh\necho '"+version+"'\n"
	if runtime.GOOS == "windows" {
		name, script = name+".cmd", "@echo "+version+"\r\n"
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o755); err != nil { //nolint:gosec // G306: an executable
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
}
