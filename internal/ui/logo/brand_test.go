package logo

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
)

func TestRenderShowsAgileLab(t *testing.T) {
	got := Render(61)
	for _, want := range []string{"by Agile Lab", "https://github.com/agile-lab-dev/bifrost-cli"} {
		if !strings.Contains(got, want) {
			t.Errorf("logo does not show %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "maximhq") {
		t.Errorf("logo still shows the upstream project:\n%s", got)
	}
}

func TestRenderLinesHaveOneWidth(t *testing.T) {
	for number, line := range strings.Split(Render(61), "\n") {
		if width := lipgloss.Width(line); width != 61 {
			t.Errorf("line %d is %d columns wide, want 61: %q", number+1, width, line)
		}
	}
}
