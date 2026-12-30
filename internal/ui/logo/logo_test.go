package logo

import (
	"strings"
	"testing"
)

func TestRenderDropsTheVersionFirst(t *testing.T) {
	got := Render(40, "v1.4.0 (c2365a9)")
	if !strings.Contains(got, "by agilelab") || strings.Contains(got, "v1.4.0") {
		t.Fatalf("expected the logo without the version, got %q", got)
	}
}

func TestRenderCompact(t *testing.T) {
	if got := Render(20, "v1.4.0"); got != "BIFROST CLI" {
		t.Fatalf("expected compact logo, got %q", got)
	}
}
