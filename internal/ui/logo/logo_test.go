package logo

import (
	"strings"
	"testing"
)

func TestRenderLarge(t *testing.T) {
	got := Render(120, false)
	if !strings.Contains(got, "████") {
		t.Fatalf("expected large logo, got %q", got)
	}
}

func TestRenderCompact(t *testing.T) {
	got := Render(20, false)
	if got != "BIFROST CLI" {
		t.Fatalf("expected compact logo, got %q", got)
	}
}
