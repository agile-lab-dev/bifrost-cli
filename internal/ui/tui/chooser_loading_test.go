package tui

import (
	"errors"
	"strings"
	"testing"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
)

func loadingChooser(status Gateway) ChooserConfig {
	cfg := gatewayChooser(ready(), status)
	cfg.DetectVersions = func() map[string]string { return map[string]string{"codex": "9.8.7"} }
	cfg.AwaitUpdate = func() string { return "v2.0.0" }
	return cfg
}

func update(m chooserModel, msg tea.Msg) (chooserModel, tea.Cmd) {
	next, cmd := m.Update(msg)
	return next.(chooserModel), cmd
}

// row is the line of the Ready screen that holds label.
func row(m chooserModel, label string) string {
	for line := range strings.SplitSeq(m.View(), "\n") {
		if strings.Contains(line, label) {
			return line
		}
	}
	return ""
}

func TestChooserOpensOnStart(t *testing.T) {
	for _, status := range []GatewayStatus{GatewayAccepted, GatewayUnreachable} {
		cfg := loadingChooser(Gateway{Status: status, Err: errors.New("down")})
		if m := newChooserModel(cfg); m.currentSummaryAction() != summaryActionLaunch {
			t.Errorf("status %d: first highlight = %d, want Start", status, m.currentSummaryAction())
		}
		if m := start(cfg); m.currentSummaryAction() != summaryActionLaunch {
			t.Errorf("status %d: highlight after the check = %d, want Start", status, m.currentSummaryAction())
		}
	}
}

func TestChooserMarksWhatIsNotKnownYet(t *testing.T) {
	m := newChooserModel(loadingChooser(Gateway{Status: GatewayAccepted, SSO: true}))
	m.plainLayout = false
	mark := spinner.MiniDot.Frames[0]
	for _, label := range []string{"Base URL", "Harness", "Enterprise SSO"} {
		if got := row(m, label); !strings.Contains(got, mark) {
			t.Errorf("%s = %q, want a spinner", label, got)
		}
	}

	m = settle(m, m.Init())

	for label, want := range map[string]string{
		"Base URL": "https://gw.example", "Harness": "Codex CLI 9.8.7", "Enterprise SSO": "sign in", "Update available": "v2.0.0",
	} {
		if got := row(m, label); !strings.Contains(got, want) || strings.Contains(got, mark) {
			t.Errorf("%s = %q, want %q and no spinner", label, got, want)
		}
	}
}

// The answer changes no row's place. The one exception is a gateway that turns
// out to offer SSO, with no project configured: the Project row then appears.
func TestChooserGatewayAnswerMovesNoRow(t *testing.T) {
	line := func(m chooserModel) int { return strings.Count(strings.Split(m.View(), "Virtual key")[0], "\n") }
	for _, sso := range []bool{true, false} {
		cfg := gatewayChooser(ready(), Gateway{Status: GatewayAccepted, SSO: sso})
		cfg.ProjectConfigured = sso
		if before, after := line(newChooserModel(cfg)), line(start(cfg)); before != after {
			t.Errorf("SSO %t: Virtual key moved from line %d to %d", sso, before, after)
		}
	}
}

func TestChooserWithoutSSOCannotSignIn(t *testing.T) {
	m := start(gatewayChooser(ready(), Gateway{Status: GatewayAccepted}))
	if got := row(m, "Enterprise SSO"); !strings.Contains(got, "not available") {
		t.Errorf("row = %q", got)
	}
	for _, action := range m.summaryActions() {
		if action == summaryActionEnterpriseSSO {
			t.Error("the row can be highlighted")
		}
	}
	if m = pressKeys(m, "a"); m.exit == ExitLogin {
		t.Error("a signs in")
	}
}

func TestChooserKeepsKnownVersionWhileDetecting(t *testing.T) {
	cfg := loadingChooser(Gateway{Status: GatewayAccepted})
	cfg.Harnesses[0].Version = "9.8.6"
	if got := row(newChooserModel(cfg), "Harness"); !strings.Contains(got, "9.8.6") {
		t.Errorf("row = %q, want the last known version", got)
	}
	start(cfg)
	if cfg.Harnesses[0].Version != "9.8.6" {
		t.Error("the caller's harness list was changed")
	}
}

func TestChooserQueuedStart(t *testing.T) {
	for _, test := range []struct {
		name string
		keys []string
		gw   Gateway
		want Exit
	}{
		{"accepted", []string{"enter"}, Gateway{Status: GatewayAccepted}, ExitLaunch},
		{"unreachable", []string{"enter"}, Gateway{Status: GatewayUnreachable, Err: errors.New("down")}, ExitLaunch},
		{"rejected", []string{"enter"}, Gateway{Status: GatewayRejected}, ExitDiscard},
		{"not queued", nil, Gateway{Status: GatewayAccepted}, ExitDiscard},
		{"cancelled", []string{"enter", "up"}, Gateway{Status: GatewayAccepted}, ExitDiscard},
		{"cancelled and queued again", []string{"enter", "up", "down", "enter"}, Gateway{Status: GatewayAccepted}, ExitLaunch},
		{"cancelled by an unbound key", []string{"enter", "z"}, Gateway{Status: GatewayAccepted}, ExitDiscard},
	} {
		t.Run(test.name, func(t *testing.T) {
			m := newChooserModel(gatewayChooser(ready(), test.gw))
			check := m.checkCmd()
			for _, key := range test.keys {
				var cmd tea.Cmd
				if m, cmd = update(m, keyMsg(key)); cmd != nil {
					t.Fatalf("key %q ran a command before the gateway answered", key)
				}
			}
			if queued := strings.Contains(m.View(), "starting when ready"); queued != m.startQueued {
				t.Errorf("the screen says queued = %t, want %t", queued, m.startQueued)
			}

			m, cmd := update(m, check())

			if m.exit != test.want || (cmd != nil) != (test.want == ExitLaunch) || m.startQueued {
				t.Errorf("exit = %d, command = %t, queued = %t, want exit %d", m.exit, cmd != nil, m.startQueued, test.want)
			}
		})
	}
}

// An answer about an old URL or key does not start the agent.
func TestChooserQueuedStartIgnoresOldAnswer(t *testing.T) {
	m := newChooserModel(gatewayChooser(ready(), Gateway{Status: GatewayAccepted}))
	m.startQueued = true
	if m, _ = update(m, gatewayMsg{seq: m.checkSeq - 1, gateway: Gateway{Status: GatewayAccepted}}); m.exit == ExitLaunch || !m.startQueued {
		t.Errorf("exit = %d, queued = %t", m.exit, m.startQueued)
	}
}

func TestChooserSpinnerStopsWithTheLastAnswer(t *testing.T) {
	m := newChooserModel(loadingChooser(Gateway{Status: GatewayAccepted}))
	m.plainLayout = false
	m, _ = m.spin()
	tick := m.spinner.Tick()
	if _, cmd := update(m, tick); cmd == nil {
		t.Fatal("the spinner stopped while values are awaited")
	}
	m, _ = update(m, gatewayMsg{seq: m.checkSeq, gateway: Gateway{Status: GatewayAccepted}})
	m, _ = update(m, versionsMsg{})
	m, cmd := update(m, tick)
	if cmd != nil || m.spinning {
		t.Error("the spinner still runs")
	}
	m, _ = m.startCheck()
	if m, cmd = m.spin(); cmd == nil || !m.spinning {
		t.Error("a new check does not start the spinner again")
	}
}

func TestChooserPlainLayoutDoesNotAnimate(t *testing.T) {
	t.Setenv("TERM_PROGRAM", "Apple_Terminal")
	if m := newChooserModel(loadingChooser(Gateway{Status: GatewayAccepted})); m.spinning || !strings.Contains(row(m, "Harness"), "...") {
		t.Errorf("spinning = %t, row = %q", m.spinning, row(m, "Harness"))
	}
}

// Claude has a row more than the others.
func TestChooserKeepsHighlightWhenAgentChanges(t *testing.T) {
	cfg := gatewayChooser(ready(), Gateway{Status: GatewayAccepted})
	cfg.Harnesses = append(cfg.Harnesses, HarnessOption{ID: "claude", Label: "Claude Code", Installed: true, SupportsModelOverride: true})
	m := pressKeys(start(cfg), "h", "down", "enter")
	if m.chosen.Harness != "claude" || m.currentSummaryAction() != summaryActionLaunch {
		t.Errorf("agent = %q, highlight = %d, want Start", m.chosen.Harness, m.currentSummaryAction())
	}
}

// y is a letter there, so the notice must not offer it.
func TestChooserOffersUpdateKeyOnlyWhereItWorks(t *testing.T) {
	c := newTestChooserWith(func(cfg *ChooserConfig) { cfg.UpdateVersion = "v2.0.0" })
	inBaseURL(c)
	if view := c.View(); !strings.Contains(view, "v2.0.0") || strings.Contains(view, "press y") {
		t.Errorf("view = %q", view)
	}
}
