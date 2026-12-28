package runtime

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/maximhq/bifrost/cli/internal/testenv"
)

// TestMain keeps the tests away from the caller's environment and home.
// Copied to helperName, the test binary stands in for bifrost as a token helper.
func TestMain(m *testing.M) {
	if filepath.Base(os.Args[0]) == helperName {
		os.Exit(runTokenHelper(os.Args[1:]))
	}
	testenv.Main(m)
}
