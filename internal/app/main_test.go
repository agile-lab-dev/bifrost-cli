package app

import (
	"testing"

	"github.com/maximhq/bifrost/cli/internal/testenv"
	"github.com/zalando/go-keyring"
)

// TestMain keeps the tests away from the caller's keyring, environment and home.
func TestMain(m *testing.M) {
	keyring.MockInit()
	testenv.Main(m)
}
