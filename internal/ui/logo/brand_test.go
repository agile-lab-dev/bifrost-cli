package logo

import (
	"regexp"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

func TestRenderShowsLogoAndVersionOverARule(t *testing.T) {
	want := "◖◯  BIFROST CLI  ·  by agilelab             v1.4.0 (c2365a9)\n" + strings.Repeat("─", 60)
	got := Render(60, "v1.4.0 (c2365a9)")
	if got != want {
		t.Errorf("logo =\n%s\nwant\n%s", got, want)
	}
	for number, line := range strings.Split(got, "\n") {
		if width := lipgloss.Width(line); width != 60 {
			t.Errorf("line %d is %d columns wide, want 60", number+1, width)
		}
	}
}

// The mark has two teals. The lettering is navy on light terminals and white on
// dark ones. Not parallel: it sets the colour profile of the default renderer.
func TestRenderColoursFollowTheTerminalBackground(t *testing.T) {
	renderer := lipgloss.DefaultRenderer()
	profile, dark := renderer.ColorProfile(), renderer.HasDarkBackground()
	t.Cleanup(func() {
		renderer.SetColorProfile(profile)
		renderer.SetHasDarkBackground(dark)
	})
	renderer.SetColorProfile(termenv.Ascii)
	want := Render(60, "v1.4.0")
	renderer.SetColorProfile(termenv.TrueColor)

	// termenv rounds some channels down by one, so match its own output.
	sequence := func(hex string) string { return termenv.TrueColor.Color(hex).Sequence(false) }
	for _, background := range []struct {
		dark          bool
		letters, none string
	}{
		{dark: true, letters: "#ffffff", none: "#0e1f53"},
		{dark: false, letters: "#0e1f53", none: "#ffffff"},
	} {
		renderer.SetHasDarkBackground(background.dark)
		got := Render(60, "v1.4.0")
		for _, hex := range []string{"#02a4bd", "#3f7f90", background.letters} {
			if !strings.Contains(got, sequence(hex)) {
				t.Errorf("dark=%t: colour %s is missing", background.dark, hex)
			}
		}
		if strings.Contains(got, sequence(background.none)) {
			t.Errorf("dark=%t: colour %s must not be used", background.dark, background.none)
		}
		plain := regexp.MustCompile("\x1b\\[[0-9;]*m").ReplaceAllString(got, "")
		if plain != want {
			t.Errorf("colour changes the text:\n%s\nwant:\n%s", plain, want)
		}
	}
}
