package runtime

import (
	"testing"

	"github.com/maximhq/bifrost/cli/internal/testenv"
)

// TestMain keeps the tests away from the caller's environment and home.
func TestMain(m *testing.M) { testenv.Main(m) }
