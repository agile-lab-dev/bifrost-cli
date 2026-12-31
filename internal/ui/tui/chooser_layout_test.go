package tui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/maximhq/bifrost/cli/internal/config"
)

// fullChooser is a Ready screen with every row.
func fullChooser(t *testing.T, gateway Gateway) ChooserConfig {
	t.Helper()
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home directory")
	}
	return ChooserConfig{
		Version: "v1.4.0", Commit: "c2365a9", ConfigSrc: filepath.Join(home, ".bifrost", "config.json"),
		Saved: Selection{
			BaseURL: "https://gw.example.com", VirtualKey: "sk-abcdefa1f", Harness: "claude", Model: "claude-opus-5-6",
			ClaudeModels: map[string]string{"opus": "p/o", "sonnet": "p/s"},
			Project:      config.Project{Name: "customer-alpha"},
		},
		Sources: Sources{Project: config.ProjectFileName}, ProjectConfigured: true,
		AgentSignedIn: true, AgentIdentity: "antonio",
		Harnesses: []HarnessOption{{
			ID: "claude", Label: "Claude Code", Version: "2.1.0 (Claude Code)", Installed: true, SupportsModelOverride: true,
		}},
		Worktree:     &WorktreeFlow{},
		CheckGateway: func(context.Context, string, string, config.Project) Gateway { return gateway },
	}
}

func sized(m chooserModel, width, height int) chooserModel {
	m.plainLayout, m.width, m.height = false, width, height
	return m
}

// The agreed screen.
func TestReadyScreen(t *testing.T) {
	m := sized(start(fullChooser(t, Gateway{Status: GatewayAccepted, SSO: true})), 62, 24)
	want := `
  ◖◯  BIFROST CLI  ·  by agilelab             v1.4.0 (c2365a9)
  ────────────────────────────────────────────────────────────

●   ▶  Start Claude Code    ↵ enter

  AGENT ──────────────────────────────────────────────────────
  w  Worktree        none
  p  Project         customer-alpha  from .bifrost.yaml
  h  Harness         Claude Code 2.1.0
  m  Model           claude-opus-5-6
  c  Claude models   2 set

  GATEWAY ───────────────────────────── ~/.bifrost/config.json
  u  Base URL        https://gw.example.com  ● connected
  a  Enterprise SSO  signed in as antonio
  v  Virtual key     sk*******a1f

  MORE ───────────────────────────────────────────────────────
  d Dashboard   r Docs   i Report issue   s Star
  x Quit & Save
  q Quit & Discard

  ↑↓ move   enter select   letters jump`
	want = strings.ReplaceAll(want, "~/.bifrost/", "~"+string(filepath.Separator)+".bifrost"+string(filepath.Separator))
	var got []string
	for line := range strings.SplitSeq(m.View(), "\n") {
		got = append(got, strings.TrimRight(line, " "))
	}
	if screen := "\n" + strings.Trim(strings.Join(got, "\n"), "\n"); screen != want {
		t.Errorf("screen:%s\nwant:%s", screen, want)
	}
}

func TestReadyScreenFits(t *testing.T) {
	statuses := map[string]Gateway{
		"accepted": {Status: GatewayAccepted, SSO: true}, "rejected": {Status: GatewayRejected, SSO: true},
		"unreachable": {Status: GatewayUnreachable, Err: errors.New("dial tcp: connection refused")},
	}
	for name, gateway := range statuses {
		for _, size := range [][2]int{{80, 24}, {62, 24}, {50, 24}} {
			cfg := fullChooser(t, gateway)
			cfg.UpdateVersion = "v2.0.0"
			m := sized(start(cfg), size[0], size[1])
			view := m.View()
			if height := lipgloss.Height(view); height > size[1] {
				t.Errorf("%s, %v: %d lines\n%s", name, size, height, view)
			}
			if width := lipgloss.Width(view); width > size[0] {
				t.Errorf("%s, %v: %d columns\n%s", name, size, width, view)
			}
			for _, want := range []string{"BIFROST", "v2.0.0", "Start", "Quit & Discard", "letters jump"} {
				if !strings.Contains(view, want) {
					t.Errorf("%s, %v: %q is missing\n%s", name, size, want, view)
				}
			}
		}
	}
}

func TestReadyScreenNarrow(t *testing.T) {
	m := sized(start(fullChooser(t, Gateway{Status: GatewayAccepted})), 40, 30)
	view := m.View()
	if strings.Contains(view, "v1.4.0") {
		t.Errorf("the version is still there:\n%s", view)
	}
	if first, second := row(m, "d Dashboard"), row(m, "s Star"); first == second {
		t.Errorf("MORE did not wrap: %q", first)
	}
	if got := row(m, "GATEWAY"); !strings.HasSuffix(got, "config.json") {
		t.Errorf("heading = %q, want the end of the path", got)
	}
}

// A long URL gives way to the answer about it, but only at the screen's edge.
func TestLongBaseURLKeepsTheDot(t *testing.T) {
	saved := ready()
	saved.BaseURL = "https://gateway.platform.example.com/bifrost"
	m := start(gatewayChooser(saved, Gateway{Status: GatewayAccepted}))
	if got := row(sized(m, 100, 24), "Base URL"); !strings.Contains(got, saved.BaseURL+"  ● connected") {
		t.Errorf("wide row = %q", got)
	}
	if got := row(sized(m, 50, 24), "Base URL"); !strings.Contains(got, "…  ● connected") || lipgloss.Width(got) > 50 {
		t.Errorf("narrow row = %q", got)
	}
}

func TestGatewayDotNamesTheAnswer(t *testing.T) {
	for want, gateway := range map[string]Gateway{
		"● connected": {Status: GatewayAccepted}, "● rejected": {Status: GatewayRejected},
		"● project refused": {Status: GatewayProjectRefused},
		"● unreachable":     {Status: GatewayUnreachable, Err: errors.New("down")},
	} {
		if got := row(start(gatewayChooser(ready(), gateway)), "Base URL"); !strings.Contains(got, want) {
			t.Errorf("row = %q, want %q", got, want)
		}
	}
}

// The letter beside a row does what enter does there, and the highlight reaches
// every row.
func TestReadyRowsShowTheirKeys(t *testing.T) {
	c := testChooser{start(fullChooser(t, Gateway{Status: GatewayAccepted, SSO: true}))}
	press := func(key string) (chooserState, tea.Msg) {
		next, cmd := c.Update(keyMsg(key))
		var answer tea.Msg
		if cmd != nil {
			answer = cmd()
		}
		return (&testChooser{next.(chooserModel)}).state(cmd), answer
	}
	for _, r := range c.visibleRows() {
		if c.currentSummaryAction() != r.action {
			t.Errorf("highlight is on %d, want %s", c.currentSummaryAction(), r.label)
		}
		label := r.label
		if r.section >= sectionLinks {
			label = "● " + r.key + " " + r.label // one of several on its line
		}
		if !strings.Contains(row(c.chooserModel, label), "● ") {
			t.Errorf("%s is not marked:\n%s", r.label, c.View())
		}
		if r.section != sectionStart {
			byEnter, enterAnswer := press("enter")
			byKey, keyAnswer := press(r.key)
			if byKey != byEnter || !reflect.DeepEqual(keyAnswer, enterAnswer) {
				t.Errorf("%s: %q gives %+v %v, enter %+v %v", r.label, r.key, byKey, keyAnswer, byEnter, enterAnswer)
			}
		}
		c.chooserModel = pressKeys(c.chooserModel, "down")
	}
	if c.currentSummaryAction() != summaryActionLaunch {
		t.Error("down does not wrap to Start")
	}
}

func TestReadyLabelsFitTheirColumn(t *testing.T) {
	for _, r := range summaryRows() {
		if len(r.label) >= labelWidth {
			t.Errorf("%q does not fit in %d columns", r.label, labelWidth)
		}
	}
}

func TestStartOffersEnterOnlyWhenHighlighted(t *testing.T) {
	m := start(gatewayChooser(ready(), Gateway{Status: GatewayAccepted}))
	if !strings.Contains(row(m, "Start"), "↵ enter") || strings.Contains(row(pressKeys(m, "down"), "Start"), "↵ enter") {
		t.Errorf("start = %q, then %q", row(m, "Start"), row(pressKeys(m, "down"), "Start"))
	}
}

// The row hides user info; the edit field keeps it, so that saving does not drop it.
func TestBaseURLRowDropsUserInfo(t *testing.T) {
	saved := ready()
	saved.BaseURL = "https://canary:canary@gw.example"
	m := sized(start(gatewayChooser(saved, Gateway{Status: GatewayAccepted})), 100, 24)
	if view := m.View(); strings.Contains(view, "canary") || !strings.Contains(view, "https://gw.example") {
		t.Errorf("Ready screen = %q", view)
	}
	if got := pressKeys(m, "u").baseInput.Value(); got != saved.BaseURL {
		t.Errorf("edit field = %q, want %q", got, saved.BaseURL)
	}
}
