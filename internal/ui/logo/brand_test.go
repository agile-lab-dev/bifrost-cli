package logo

import (
	"regexp"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

func TestRenderShowsAgileLab(t *testing.T) {
	got := Render(61)
	for _, want := range []string{
		"▛▀▖▜▘▛▀▘▛▀▖▞▀▖▞▀▖▀▛▘", // BIFROST, first line
		"▀▀ ▀▘▘  ▘ ▘▝▀ ▝▀  ▘",  // BIFROST, last line
		"CLI  ·  by agilelab",
		"https://github.com/agile-lab-dev/bifrost-cli",
	} {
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
	want := Render(61)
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
		got := Render(61)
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
