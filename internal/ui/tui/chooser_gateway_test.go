package tui

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/maximhq/bifrost/cli/internal/config"
)

// gatewayChooser is a chooser at a gateway that accepts the virtual key "good",
// and answers any other with reply.
func gatewayChooser(saved Selection, reply Gateway) ChooserConfig {
	return ChooserConfig{
		Saved: saved,
		Harnesses: []HarnessOption{{
			ID: "codex", Label: "Codex CLI", Installed: true, SupportsModelOverride: true,
		}},
		CheckGateway: func(_ context.Context, _, virtualKey string, _ config.Project) Gateway {
			if virtualKey == "good" {
				return Gateway{Status: GatewayAccepted, SSO: reply.SSO}
			}
			return reply
		},
	}
}

func ready() Selection {
	return Selection{BaseURL: "https://gw.example", Harness: "codex", Model: "p/m"}
}

// settle delivers the answers of cmd to m.
func settle(m chooserModel, cmd tea.Cmd) chooserModel {
	if cmd == nil {
		return m
	}
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, c := range batch {
			m = settle(m, c)
		}
		return m
	}
	next, more := m.Update(msg)
	switch msg.(type) {
	case gatewayMsg, modelsMsg: // their follow-up is a gateway check
		return settle(next.(chooserModel), more)
	}
	return next.(chooserModel)
}

func start(cfg ChooserConfig) chooserModel {
	m := newChooserModel(cfg)
	return settle(m, m.Init())
}

func pressKeys(m chooserModel, keys ...string) chooserModel {
	for _, key := range keys {
		next, cmd := m.Update(keyMsg(key))
		m = next.(chooserModel)
		if m.exit == ExitDiscard {
			m = settle(m, cmd)
		}
	}
	return m
}

func gatedActions() []summaryAction {
	return []summaryAction{summaryActionHarness, summaryActionModel, summaryActionLaunch}
}

func wantGated(t *testing.T, m chooserModel, gated bool) {
	t.Helper()
	actions := m.summaryActions()
	for _, action := range gatedActions() {
		found := slices.Contains(actions, action)
		if found == gated {
			t.Errorf("action %d selectable = %t, want %t", action, found, !gated)
		}
	}
}

func TestChooserRejectedGatewayDisablesAgentRows(t *testing.T) {
	m := start(gatewayChooser(ready(), Gateway{Status: GatewayRejected}))

	wantGated(t, m, true)
	for _, key := range []string{"h", "m", "c"} {
		if got := pressKeys(m, key); got.phase != phaseSummary || got.exit != ExitDiscard {
			t.Errorf("key %q: phase = %d, exit = %d, want to stay on Ready", key, got.phase, got.exit)
		}
	}
	view := m.View()
	if !strings.Contains(view, "virtual key (v)") || strings.Contains(view, "sign in (a)") {
		t.Errorf("hint = %q, want the virtual key only", view)
	}
}

func TestChooserRejectedGatewayOffersSSO(t *testing.T) {
	m := start(gatewayChooser(ready(), Gateway{Status: GatewayRejected, SSO: true}))

	if view := m.View(); !strings.Contains(view, "sign in (a)") {
		t.Errorf("view = %q, want the SSO hint", view)
	}
}

func TestChooserAcceptedGatewayEnablesEverything(t *testing.T) {
	wantGated(t, start(gatewayChooser(ready(), Gateway{Status: GatewayAccepted})), false)
}

func TestChooserDisablesAgentRowsWhileChecking(t *testing.T) {
	actions := newChooserModel(gatewayChooser(ready(), Gateway{Status: GatewayAccepted})).summaryActions()

	for action, want := range map[summaryAction]bool{
		summaryActionHarness: false, summaryActionModel: false, summaryActionLaunch: true, // start can wait
	} {
		if got := slices.Contains(actions, action); got != want {
			t.Errorf("action %d selectable = %t, want %t", action, got, want)
		}
	}
}

func TestChooserUncheckedGatewayStaysEnabledAndWarns(t *testing.T) {
	m := start(gatewayChooser(ready(), Gateway{Status: GatewayUnreachable, Err: errors.New("HTTP 500")}))

	wantGated(t, m, false)
	if view := m.View(); !strings.Contains(view, "HTTP 500") {
		t.Errorf("view = %q, want the warning", view)
	}
}

func TestChooserValidKeyEnablesRowsWithoutRestart(t *testing.T) {
	m := start(gatewayChooser(ready(), Gateway{Status: GatewayRejected}))

	m = pressKeys(m, "v", "good", "enter")

	wantGated(t, m, false)
}

func TestChooserFirstRunRejectionShowsReady(t *testing.T) {
	m := start(gatewayChooser(Selection{}, Gateway{Status: GatewayRejected}))

	m = pressKeys(m, "https://gw.example", "enter", "enter")

	if m.phase != phaseSummary {
		t.Fatalf("phase = %d, want Ready", m.phase)
	}
	wantGated(t, m, true)
	if m = pressKeys(m, "v", "good", "enter"); m.phase != phaseHarness {
		t.Fatalf("phase = %d, want the first run to resume", m.phase)
	}
}

func TestChooserUnsavedURLOffersSSOSignIn(t *testing.T) {
	m := start(gatewayChooser(Selection{}, Gateway{Status: GatewayRejected, SSO: true}))

	m = pressKeys(m, "https://gw.example", "enter", "enter", "a")

	if m.exit != ExitLogin || m.result().Edits.BaseURL == nil {
		t.Fatalf("exit = %d, edits = %+v, want a sign-in that saves the URL", m.exit, m.result().Edits)
	}
}

func TestChooserRejectedGatewayCrossesOutAgentRows(t *testing.T) {
	view := start(gatewayChooser(ready(), Gateway{Status: GatewayRejected})).View()

	if got := strings.Count(view, "✗ "); got != len(gatedActions()) {
		t.Errorf("crossed rows = %d, want %d in %q", got, len(gatedActions()), view)
	}
}

func TestChooserCheckingGatewayDoesNotCrossOutRows(t *testing.T) {
	view := newChooserModel(gatewayChooser(ready(), Gateway{Status: GatewayAccepted})).View()

	if strings.Contains(view, "✗") {
		t.Errorf("view = %q, want no crossed rows while checking", view)
	}
}
