package tui

import (
	"context"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/maximhq/bifrost/cli/internal/config"
)

func TestPrefersPlainChooserLayoutAppleTerminal(t *testing.T) {
	t.Setenv("TERM_PROGRAM", "Apple_Terminal")
	if !prefersPlainChooserLayout() {
		t.Fatal("expected Apple Terminal to use the plain chooser layout")
	}

	t.Setenv("TERM_PROGRAM", "iTerm.app")
	if prefersPlainChooserLayout() {
		t.Fatal("did not expect iTerm to use the plain chooser layout")
	}
}

func TestRenderPlainChooserView(t *testing.T) {
	out := renderPlainChooserView("Ready", "base url\nmodel", "enter launch")

	for _, want := range []string{"BIFROST CLI", "Ready", "base url", "model", "enter launch"} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected output to contain %q, got %q", want, out)
		}
	}
}

func TestChooserViewShowsUpdatePrompt(t *testing.T) {
	m := newChooserModel(ChooserConfig{
		Version:       "v1.0.0",
		Commit:        "abc123",
		ConfigSrc:     "test",
		UpdateVersion: "v1.2.3",
	})
	m.phase = phaseSummary

	view := m.View()

	for _, want := range []string{"Update available:", "bifrost v1.2.3", "press y to update now"} {
		if !strings.Contains(view, want) {
			t.Fatalf("expected chooser view to contain %q, got %q", want, view)
		}
	}
}

func TestChooserUpdateShortcutRequestsUpdate(t *testing.T) {
	m := newChooserModel(ChooserConfig{
		UpdateVersion: "v1.2.3",
	})
	// Move to a non-text-entry phase so 'y' isn't consumed by the input field.
	m.phase = phaseSummary

	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
	got := next.(chooserModel)

	if got.exit != ExitUpdate {
		t.Fatal("expected y to request update when update is available")
	}
}

func TestChooserSummaryArrowEnterOpensSelectedOption(t *testing.T) {
	m := newChooserModel(ChooserConfig{
		Saved: Selection{BaseURL: "http://localhost:8080", Harness: "codex", Model: "gpt-4o-mini"},

		Harnesses: []HarnessOption{{
			ID:                    "codex",
			Label:                 "Codex CLI",
			Installed:             true,
			SupportsModelOverride: true,
		}},
	})

	for range 3 { // Start, harness, model, base URL
		next, _ := m.Update(tea.KeyMsg{Type: tea.KeyDown})
		m = next.(chooserModel)
	}
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	got := next.(chooserModel)
	if got.phase != phaseSummary || got.editing != fieldBaseURL {
		t.Fatalf("expected enter on the base URL row to edit base URL inline, phase=%v editing=%v", got.phase, got.editing)
	}

	next, _ = got.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("-edited")})
	got = next.(chooserModel)
	if !strings.Contains(got.baseInput.Value(), "-edited") {
		t.Fatalf("expected base URL input to update inline, got %q", got.baseInput.Value())
	}

	next, _ = got.Update(tea.KeyMsg{Type: tea.KeyEsc})
	got = next.(chooserModel)
	if got.editing != fieldNone || got.chosen.BaseURL != "http://localhost:8080" {
		t.Fatalf("expected esc to cancel inline edit, editing=%v baseURL=%q", got.editing, got.chosen.BaseURL)
	}

	m = newChooserModel(ChooserConfig{
		Saved: Selection{BaseURL: "http://localhost:8080", Harness: "codex", Model: "gpt-4o-mini"},

		Harnesses: []HarnessOption{{
			ID:                    "codex",
			Label:                 "Codex CLI",
			Installed:             true,
			SupportsModelOverride: true,
		}},
		FetchModels: func(context.Context, string, string, config.Project) ([]string, error) {
			return []string{"gpt-4o-mini"}, nil
		},
	})
	for i := 0; i < 2; i++ {
		next, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
		m = next.(chooserModel)
	}
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	got = next.(chooserModel)
	if got.phase != phaseModel || got.returnTo != phaseSummary || !got.loading || cmd == nil {
		t.Fatalf("expected enter on model row to fetch models, phase=%v returnTo=%v loading=%v cmdNil=%v", got.phase, got.returnTo, got.loading, cmd == nil)
	}
}

func TestChooserModelManualEntryIsSelectable(t *testing.T) {
	m := newChooserModel(ChooserConfig{})
	m.phase = phaseModel
	m.models = []string{"claude-sonnet-4", "gpt-4o-mini"}
	m.filterInput.SetValue("custom-model")
	m.filterInput.Focus()

	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = next.(chooserModel)
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = next.(chooserModel)

	if !m.modelManualSelected {
		t.Fatal("expected down navigation to select the manual model entry")
	}

	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	got := next.(chooserModel)
	if got.phase != phaseSummary || got.chosen.Model != "custom-model" {
		t.Fatalf("expected manual model to be selected, phase=%v model=%q", got.phase, got.chosen.Model)
	}
}

func TestChooserModelPickerRendersSearchInputAboveResults(t *testing.T) {
	m := newChooserModel(ChooserConfig{})
	m.phase = phaseModel
	m.models = []string{"claude-sonnet-4", "gpt-4o-mini"}
	m.filterInput.SetValue("claude")

	view := m.View()
	searchIdx := strings.Index(view, "Search model")
	inputIdx := strings.Index(view, "> claude")
	resultsIdx := strings.Index(view, "Filtered results")
	modelIdx := strings.Index(view, "claude-sonnet-4")

	if searchIdx == -1 || inputIdx == -1 || resultsIdx == -1 || modelIdx == -1 {
		t.Fatalf("expected search input and filtered results in view, got %q", view)
	}
	if searchIdx >= inputIdx || inputIdx >= resultsIdx || resultsIdx >= modelIdx {
		t.Fatalf("expected search input above filtered results, indexes search=%d input=%d results=%d model=%d", searchIdx, inputIdx, resultsIdx, modelIdx)
	}
	if strings.Contains(view, "\nenter\n") {
		t.Fatalf("did not expect separate enter section in model picker, got %q", view)
	}
}

func TestChooserModelLoadingRendersInsidePopupWhenOpenedFromSummary(t *testing.T) {
	m := newChooserModel(ChooserConfig{
		Saved: Selection{BaseURL: "http://localhost:8080", Harness: "codex", Model: "gpt-4o-mini"},

		Harnesses: []HarnessOption{{
			ID:                    "codex",
			Label:                 "Codex CLI",
			Installed:             true,
			SupportsModelOverride: true,
		}},
	})
	m.phase = phaseModel
	m.returnTo = phaseSummary
	m.loading = true

	view := m.View()
	loadingIdx := strings.Index(view, "loading models from /v1/models...")
	popupIdx := strings.Index(view, "Model")

	if loadingIdx == -1 || popupIdx == -1 {
		t.Fatalf("expected loading message inside model popup, got %q", view)
	}
	if strings.Count(view, "┌") > 1 {
		t.Fatalf("expected a single popup border while loading, got %q", view)
	}
}

func TestChooserPopupUsesBifrostCLIHeading(t *testing.T) {
	m := newChooserModel(ChooserConfig{
		Saved: Selection{BaseURL: "http://localhost:8080", Harness: "codex", Model: "gpt-4o-mini"},

		Harnesses: []HarnessOption{{
			ID:                    "codex",
			Label:                 "Codex CLI",
			Installed:             true,
			SupportsModelOverride: true,
		}},
	})
	m.phase = phaseModel
	m.returnTo = phaseSummary
	m.models = []string{"gpt-4o-mini"}

	view := m.View()
	if !strings.Contains(view, "Bifrost CLI") {
		t.Fatalf("expected selector popup to use Bifrost CLI heading, got %q", view)
	}
	if strings.Contains(view, "Ready to launch") {
		t.Fatalf("did not expect selector popup to show Ready to launch heading, got %q", view)
	}
}

func TestChooserSummaryUsesActionLabels(t *testing.T) {
	m := newChooserModel(ChooserConfig{
		Saved: Selection{BaseURL: "http://localhost:8080", Harness: "codex", Model: "gpt-4o-mini"},

		Harnesses: []HarnessOption{{
			ID:                    "codex",
			Label:                 "Codex CLI",
			Installed:             true,
			SupportsModelOverride: true,
		}},
	})

	view := m.View()
	if !strings.Contains(view, "Start") || !strings.Contains(view, "Codex CLI") {
		t.Fatalf("expected summary to show Start <harness>, got %q", view)
	}
	if !strings.Contains(view, "Quit & Save") || !strings.Contains(view, "Quit & Discard") {
		t.Fatalf("expected summary to show both quit rows, got %q", view)
	}
	if strings.Contains(view, "start Codex CLI") || strings.Contains(view, "Exit") {
		t.Fatalf("did not expect old launch/quit labels, got %q", view)
	}
}

func TestChooserOffersEnterpriseSSOAction(t *testing.T) {
	m := newChooserModel(ChooserConfig{
		Saved:                  Selection{BaseURL: "https://gateway.example", Harness: "codex", Model: "gpt-4o-mini"},
		EnterpriseSSOAvailable: true,

		Harnesses: []HarnessOption{{
			ID: "codex", Label: "Codex CLI", Installed: true, SupportsModelOverride: true,
		}},
	})

	view := m.View()
	if !strings.Contains(view, "Enterprise SSO") || !strings.Contains(view, "sign in") {
		t.Fatalf("expected a discoverable Enterprise SSO sign-in action, got %q", view)
	}
}

func TestChooserHidesEnterpriseSSOWhenGatewayDoesNotSupportIt(t *testing.T) {
	m := newChooserModel(ChooserConfig{
		Saved: Selection{BaseURL: "http://localhost:8080", Harness: "codex", Model: "gpt-4o-mini"},

		Harnesses: []HarnessOption{{
			ID: "codex", Label: "Codex CLI", Installed: true, SupportsModelOverride: true,
		}},
	})

	if view := m.View(); strings.Contains(view, "Enterprise SSO") {
		t.Fatalf("did not expect an Enterprise SSO action for an unsupported gateway, got %q", view)
	}
	for _, action := range m.summaryActions() {
		if action == summaryActionEnterpriseSSO {
			t.Fatal("unsupported Enterprise SSO action remained keyboard-selectable")
		}
	}
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
	if next.(chooserModel).exit == ExitLogin {
		t.Fatal("hidden Enterprise SSO shortcut requested login")
	}
	m.phase = phaseVirtualKey
	if view := m.View(); strings.Contains(view, "Enterprise SSO") {
		t.Fatalf("did not expect an Enterprise SSO hint during virtual-key entry, got %q", view)
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyF2})
	if next.(chooserModel).exit == ExitLogin {
		t.Fatal("hidden Enterprise SSO F2 shortcut requested login")
	}
}

func TestChooserSummaryAlignsEnterpriseSSOValue(t *testing.T) {
	m := newChooserModel(ChooserConfig{
		Saved:                  Selection{BaseURL: "https://gateway.example", Harness: "codex", Model: "gpt-4o-mini"},
		EnterpriseSSOAvailable: true,

		Harnesses: []HarnessOption{{
			ID: "codex", Label: "Codex CLI", Installed: true, SupportsModelOverride: true,
		}},
	})
	m.summaryIdx = m.summaryIndexForAction(summaryActionEnterpriseSSO)
	m.plainLayout = true

	baseURLColumn, ssoColumn := -1, -1
	for line := range strings.SplitSeq(m.View(), "\n") {
		switch {
		case strings.Contains(line, "Base URL"):
			baseURLColumn = lipgloss.Width(line[:max(0, strings.Index(line, "https://gateway.example"))])
		case strings.Contains(line, "Enterprise SSO"):
			ssoColumn = lipgloss.Width(line[:max(0, strings.Index(line, "sign in"))])
		}
	}

	if baseURLColumn <= 0 || ssoColumn <= 0 {
		t.Fatalf("expected Base URL and Enterprise SSO summary rows, got %q", m.View())
	}
	if ssoColumn != baseURLColumn {
		t.Fatalf("expected aligned summary values, Base URL column=%d Enterprise SSO column=%d", baseURLColumn, ssoColumn)
	}
}

func TestChooserEnterpriseSSOActionRequestsLoginOrLogout(t *testing.T) {
	baseConfig := ChooserConfig{
		Saved:                  Selection{BaseURL: "https://gateway.example", Harness: "codex", Model: "gpt-4o-mini"},
		EnterpriseSSOAvailable: true,

		Harnesses: []HarnessOption{{
			ID: "codex", Label: "Codex CLI", Installed: true, SupportsModelOverride: true,
		}},
	}

	t.Run("login", func(t *testing.T) {
		m := newChooserModel(baseConfig)
		m.summaryIdx = m.summaryIndexForAction(summaryActionEnterpriseSSO)
		next, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
		got := next.(chooserModel)
		if got.exit != ExitLogin {
			t.Fatalf("exit=%v", got.exit)
		}
	})

	t.Run("logout", func(t *testing.T) {
		cfg := baseConfig
		cfg.AgentSignedIn = true
		cfg.AgentIdentity = "developer@example.com"
		cfg.UpdateVersion = "v99.0.0"
		m := newChooserModel(cfg)
		m.summaryIdx = m.summaryIndexForAction(summaryActionEnterpriseSSO)
		if view := m.View(); !strings.Contains(view, "signed in as developer@example.com") {
			t.Fatalf("expected signed-in identity, got %q", view)
		}
		if view := m.View(); !strings.Contains(view, "Press Enter to sign out") || strings.Contains(view, "select to sign out") {
			t.Fatalf("expected a compact contextual sign-out hint, got %q", view)
		}
		next, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
		got := next.(chooserModel)
		if got.exit != ExitDiscard || got.prompt != promptSignOut {
			t.Fatalf("exit=%v prompt=%v", got.exit, got.prompt)
		}
		if view := got.View(); !strings.Contains(view, "Sign out of developer@example.com?") {
			t.Fatalf("expected in-place sign-out confirmation, got %q", view)
		}
		next, cmd := got.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
		got = next.(chooserModel)
		if got.exit != ExitLogout || got.prompt != promptNone || cmd == nil {
			t.Fatalf("expected y to request logout instead of update, exit=%v prompt=%v", got.exit, got.prompt)
		}
	})

	t.Run("logout cancellation stays in chooser", func(t *testing.T) {
		cfg := baseConfig
		cfg.AgentSignedIn = true
		m := newChooserModel(cfg)
		m.summaryIdx = m.summaryIndexForAction(summaryActionEnterpriseSSO)
		next, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
		got := next.(chooserModel)
		if view := got.View(); !strings.Contains(view, "Sign out of Enterprise SSO?") {
			t.Fatalf("expected fallback sign-out identity, got %q", view)
		}
		next, cmd := got.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})
		got = next.(chooserModel)
		if got.exit != ExitDiscard || got.prompt != promptNone || cmd != nil || got.phase != phaseSummary {
			t.Fatalf("expected n to cancel in place, exit=%v prompt=%v phase=%v", got.exit, got.prompt, got.phase)
		}
	})

	t.Run("logout supports arrows and enter", func(t *testing.T) {
		cfg := baseConfig
		cfg.AgentSignedIn = true
		m := newChooserModel(cfg)
		m.summaryIdx = m.summaryIndexForAction(summaryActionEnterpriseSSO)
		next, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
		got := next.(chooserModel)
		next, _ = got.Update(tea.KeyMsg{Type: tea.KeyLeft})
		got = next.(chooserModel)
		if got.promptIdx != 0 {
			t.Fatalf("expected left arrow to select Yes, index=%d", got.promptIdx)
		}
		next, cmd := got.Update(tea.KeyMsg{Type: tea.KeyEnter})
		got = next.(chooserModel)
		if got.exit != ExitLogout || cmd == nil {
			t.Fatal("expected Enter on Yes to request logout and quit")
		}
	})

	t.Run("edited URL cannot reuse old gateway capability", func(t *testing.T) {
		cfg := baseConfig
		cfg.AgentSignedIn = true
		m := newChooserModel(cfg)
		m.chosen.BaseURL = "https://other-gateway.example"
		next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
		got := next.(chooserModel)
		if got.exit != ExitDiscard || got.enterpriseSSOVisible() {
			t.Fatalf("exit=%v", got.exit)
		}
	})
}

func TestChooserSignedInF2CancelReturnsToVirtualKeyEntry(t *testing.T) {
	m := newChooserModel(ChooserConfig{
		Saved:         Selection{BaseURL: "https://gateway.example"},
		AgentSignedIn: true,
	})
	m.phase = phaseVirtualKey
	m.vkInput.Focus()

	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyF2})
	got := next.(chooserModel)
	if got.prompt != promptSignOut || got.phase != phaseVirtualKey {
		t.Fatalf("expected F2 to open sign-out confirmation, prompt=%v phase=%v", got.prompt, got.phase)
	}

	next, cmd := got.Update(tea.KeyMsg{Type: tea.KeyEsc})
	got = next.(chooserModel)
	if got.prompt != promptNone || got.phase != phaseVirtualKey || !got.vkInput.Focused() || cmd != nil {
		t.Fatalf("expected Escape to return to virtual-key entry, prompt=%v phase=%v focused=%v", got.prompt, got.phase, got.vkInput.Focused())
	}
}

func TestChooserVirtualKeyEntryKeepsLettersAndUsesF2ForSSO(t *testing.T) {
	m := newChooserModel(ChooserConfig{Saved: Selection{BaseURL: "https://gateway.example"}, EnterpriseSSOAvailable: true})
	m.phase = phaseVirtualKey
	m.vkInput.Focus()

	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
	got := next.(chooserModel)
	if got.exit == ExitLogin || got.vkInput.Value() != "a" {
		t.Fatalf("typing a produced exit=%v value=%q", got.exit, got.vkInput.Value())
	}

	next, _ = got.Update(tea.KeyMsg{Type: tea.KeyF2})
	got = next.(chooserModel)
	if got.exit != ExitLogin {
		t.Fatal("expected F2 to request Enterprise SSO sign in")
	}
}

func TestChooserSummaryMasksVirtualKeyAfterSave(t *testing.T) {
	m := newChooserModel(ChooserConfig{
		Saved: Selection{BaseURL: "http://localhost:8080", VirtualKey: "sk-abcdefxyz", Harness: "codex", Model: "gpt-4o-mini"},

		Harnesses: []HarnessOption{{
			ID:                    "codex",
			Label:                 "Codex CLI",
			Installed:             true,
			SupportsModelOverride: true,
		}},
	})

	view := m.View()
	if !strings.Contains(view, "sk*******xyz") {
		t.Fatalf("expected summary to show masked virtual key, got %q", view)
	}
	if strings.Contains(view, "sk-abcdefxyz") {
		t.Fatalf("expected summary not to show full virtual key after save, got %q", view)
	}
}

// TestChooserAuthSummaryReflectsEditedBaseURL verifies the "Auth" summary
// line stops showing "Enterprise SSO" once the Base URL is edited away from
// the trusted profile URL, since changing the gateway ends
// its session: the launch withholds the SSO token in that case — the display must
// not claim SSO will be used when it won't.
func TestChooserAuthSummaryReflectsEditedBaseURL(t *testing.T) {
	m := newChooserModel(ChooserConfig{
		Saved:                  Selection{BaseURL: "https://gateway.example", Harness: "codex", Model: "gpt-4o-mini"},
		EnterpriseSSOAvailable: true,
		AgentSignedIn:          true,

		Harnesses: []HarnessOption{{
			ID: "codex", Label: "Codex CLI", Installed: true, SupportsModelOverride: true,
		}},
	})

	view := m.View()
	if !strings.Contains(view, "Enterprise SSO") || !strings.Contains(view, "signed in") {
		t.Fatalf("expected initial summary (unedited, trusted URL) to show Enterprise SSO auth, got %q", view)
	}

	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'u'}})
	got := next.(chooserModel)
	got.baseInput.SetValue("https://typo-gateway.example")
	next, _ = got.Update(tea.KeyMsg{Type: tea.KeyEnter})
	got = next.(chooserModel)

	view = got.View()
	if got.enterpriseSSOVisible() || strings.Contains(view, "signed in") {
		t.Fatalf("expected summary to hide Enterprise SSO after editing away from the capability-checked gateway, got %q", view)
	}
}

func TestChooserSummaryVirtualKeyVisibleWhileEditing(t *testing.T) {
	m := newChooserModel(ChooserConfig{
		Saved: Selection{BaseURL: "http://localhost:8080", VirtualKey: "sk-abcdefxyz", Harness: "codex", Model: "gpt-4o-mini"},

		Harnesses: []HarnessOption{{
			ID:                    "codex",
			Label:                 "Codex CLI",
			Installed:             true,
			SupportsModelOverride: true,
		}},
	})

	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'v'}})
	got := next.(chooserModel)
	if got.editing != fieldVirtualKey {
		t.Fatalf("expected v to edit virtual key, editing=%v", got.editing)
	}

	view := got.View()
	if !strings.Contains(view, "sk-abcdefxyz") {
		t.Fatalf("expected full virtual key to be visible while editing, got %q", view)
	}

	next, _ = got.Update(tea.KeyMsg{Type: tea.KeyEnter})
	got = next.(chooserModel)
	view = got.View()
	if !strings.Contains(view, "sk*******xyz") || strings.Contains(view, "sk-abcdefxyz") {
		t.Fatalf("expected saved virtual key to be masked, got %q", view)
	}
}

func TestInstallConfirmIsACenteredPopupWithItsCommand(t *testing.T) {
	m := newConfirm(promptInstall, "Opencode is not installed. Install now?")
	m.command = "npm install -g --allow-scripts=@opencode/cli @opencode/cli"
	m.width, m.height = 100, 30

	view := m.View()
	for _, want := range []string{"Install coding agent", m.question, "command: " + m.command, "[ Yes ]"} {
		if !strings.Contains(view, want) {
			t.Fatalf("expected install confirm view to contain %q, got %q", want, view)
		}
	}
	top, _, found := strings.Cut(view, "╭")
	if !found || !strings.HasPrefix(view, "\n") || !strings.HasSuffix(top, "  ") {
		t.Fatalf("expected a centered popup, got %q", view)
	}
	if m.Init() == nil {
		t.Fatal("expected the chooser's last screen to be cleared")
	}
}

func TestChooserStartReplacesASavedAgentThatIsGone(t *testing.T) {
	m := newChooserModel(ChooserConfig{
		Saved:     Selection{BaseURL: "http://localhost:8080", Harness: "antigravity", Model: "p/m"},
		Harnesses: []HarnessOption{{ID: "claude", Label: "Claude Code", Installed: true}},
	})

	got := press(m, "enter")

	if got.exit != ExitLaunch || got.chosen.Harness != "claude" {
		t.Fatalf("exit = %v, harness = %q", got.exit, got.chosen.Harness)
	}
	// app launches the edited agent, not the one the chooser shows.
	if edit := got.edits().Harness; edit == nil || *edit != "claude" {
		t.Fatalf("harness edit = %v", edit)
	}
}
