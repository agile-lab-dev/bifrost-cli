package tui

import (
	"testing"

	"github.com/charmbracelet/lipgloss"
)

func TestLinksPointToAgileLab(t *testing.T) {
	for name, link := range map[string]struct{ got, want string }{
		"docs":   {docsURL, "https://agile-lab-dev.github.io/bifrost-cli/"},
		"issues": {issuesURL, "https://github.com/agile-lab-dev/bifrost-cli/issues/new"},
		"repo":   {repoURL, "https://github.com/agile-lab-dev/bifrost-cli"},
	} {
		if link.got != link.want {
			t.Errorf("%s link is %q, want %q", name, link.got, link.want)
		}
	}
}

func TestChooserHeadingsUseAgileLabTeal(t *testing.T) {
	st := newChooserStyles()
	if got := st.brand.GetForeground(); got != lipgloss.Color("#02a4bd") {
		t.Errorf("brand colour is %v, want #02a4bd", got)
	}
	if got := st.accent.GetForeground(); got != lipgloss.Color("28") {
		t.Errorf("selection green is %v, want 28", got)
	}
	if got := st.errorStyle.GetForeground(); got != lipgloss.Color("196") {
		t.Errorf("error red is %v, want 196", got)
	}
}
