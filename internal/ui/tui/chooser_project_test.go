package tui

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/maximhq/bifrost/cli/internal/config"
)

// projectGateway accepts every project but "refused", and records what it was
// asked about.
type projectGateway struct {
	listed, checked []config.Project
}

func (g *projectGateway) chooser(current config.Project) ChooserConfig {
	cfg := gatewayChooser(ready(), Gateway{})
	cfg.Saved.VirtualKey = "good"
	cfg.Saved.Project = current
	if current != (config.Project{}) {
		cfg.Sources.Project, cfg.ProjectConfigured = config.ProjectFileName, true
	}
	cfg.FetchModels = func(_ context.Context, _, _ string, project config.Project) ([]string, error) {
		g.listed = append(g.listed, project)
		if project.Name == "refused" {
			return nil, errors.New("access_blocked: no such project")
		}
		return []string{"p/m"}, nil
	}
	cfg.CheckGateway = func(_ context.Context, _, _ string, project config.Project) Gateway {
		g.checked = append(g.checked, project)
		if project.Name == "refused" {
			return Gateway{Status: GatewayProjectRefused}
		}
		return Gateway{Status: GatewayAccepted}
	}
	return cfg
}

// retype replaces the picker's text.
func retype(m chooserModel, text string) chooserModel {
	for range len(m.projectInput.Value()) {
		m = pressKeys(m, "backspace")
	}
	for _, r := range text {
		m = pressKeys(m, string(r))
	}
	return m
}

var alpha = config.Project{Name: "alpha"}

func TestProjectRowNeedsSSOOrAConfiguredProject(t *testing.T) {
	without := start((&projectGateway{}).chooser(config.Project{}))
	if strings.Contains(without.View(), "Project") || pressKeys(without, "p").phase != phaseSummary {
		t.Errorf("the row or its key is there:\n%s", without.View())
	}
	sso := gatewayChooser(ready(), Gateway{Status: GatewayAccepted, SSO: true})
	for name, cfg := range map[string]ChooserConfig{"SSO": sso, "a file": (&projectGateway{}).chooser(alpha)} {
		m := start(cfg)
		if !strings.Contains(m.View(), "Project") || pressKeys(m, "p").phase != phaseProject {
			t.Errorf("%s: no row or key:\n%s", name, m.View())
		}
	}
}

func TestProjectPickerStartsFromTheCurrentProject(t *testing.T) {
	gateway := &projectGateway{}

	view := pressKeys(start(gateway.chooser(alpha)), "p").View()

	for _, want := range []string{"alpha", "from .bifrost.yaml", "none", `Use ID "alpha"`, `● Use name "alpha"`, "cannot be listed"} {
		if !strings.Contains(view, want) {
			t.Errorf("%q is missing:\n%s", want, view)
		}
	}
	if len(gateway.listed) != 0 {
		t.Errorf("opening the picker asked the gateway: %+v", gateway.listed)
	}
}

func TestChoosingAnAcceptedProject(t *testing.T) {
	gateway := &projectGateway{}
	m := retype(pressKeys(start(gateway.chooser(alpha)), "p"), "beta")

	m = pressKeys(m, "enter")

	beta := config.Project{Name: "beta"}
	if m.phase != phaseSummary || m.chosen.Project != beta {
		t.Fatalf("phase %d, project %+v", m.phase, m.chosen.Project)
	}
	// The accepted listing is the gateway check: nothing is asked twice.
	if !slices.Equal(gateway.listed, []config.Project{beta}) || !slices.Equal(gateway.checked, []config.Project{alpha}) {
		t.Errorf("listed %+v, checked %+v", gateway.listed, gateway.checked)
	}
	edits := m.edits()
	if edits.Project == nil || *edits.Project != beta || len(edits.Unsaved()) != 0 {
		t.Errorf("edits = %+v", edits)
	}
	if strings.Contains(m.View(), "from .bifrost.yaml") {
		t.Errorf("the choice still names the file:\n%s", m.View())
	}
}

func TestChoosingAProjectByID(t *testing.T) {
	m := pressKeys(start((&projectGateway{}).chooser(alpha)), "p", "up")

	m = pressKeys(m, "enter")

	if m.chosen.Project != (config.Project{ID: "alpha"}) {
		t.Errorf("project %+v", m.chosen.Project)
	}
}

func TestChoosingNoProject(t *testing.T) {
	gateway := &projectGateway{}
	m := pressKeys(start(gateway.chooser(alpha)), "p", "up", "up")

	m = pressKeys(m, "enter")

	if m.phase != phaseSummary || m.chosen.Project != (config.Project{}) || len(gateway.listed) != 0 {
		t.Errorf("phase %d, project %+v, listed %+v", m.phase, m.chosen.Project, gateway.listed)
	}
	if edits := m.edits(); edits.Project == nil || *edits.Project != (config.Project{}) {
		t.Errorf("edits = %+v", edits)
	}
	if !strings.Contains(m.View(), "Project") {
		t.Errorf("the row is gone:\n%s", m.View())
	}
}

func TestARefusedChoiceKeepsThePickerOpen(t *testing.T) {
	m := retype(pressKeys(start((&projectGateway{}).chooser(alpha)), "p"), "refused")

	m = pressKeys(m, "enter")

	if m.phase != phaseProject || m.chosen.Project != alpha || !strings.Contains(m.View(), "no such project") {
		t.Errorf("phase %d, project %+v\n%s", m.phase, m.chosen.Project, m.View())
	}
	if m = pressKeys(m, "esc"); m.phase != phaseSummary || m.chosen.Project != alpha {
		t.Errorf("after esc: phase %d, project %+v", m.phase, m.chosen.Project)
	}
}

// An answer that arrives after esc changes nothing.
func TestALateProjectAnswerIsIgnored(t *testing.T) {
	m := retype(pressKeys(start((&projectGateway{}).chooser(alpha)), "p"), "beta")
	next, check := m.Update(keyMsg("enter"))

	m = settle(pressKeys(next.(chooserModel), "esc", "p"), check)

	if m.phase != phaseProject || m.chosen.Project != alpha {
		t.Errorf("phase %d, project %+v", m.phase, m.chosen.Project)
	}
}

func TestARefusedProjectOfTheFileBlocksStartAndCanBeChanged(t *testing.T) {
	m := start((&projectGateway{}).chooser(config.Project{Name: "refused"}))
	wantGated(t, m, true)
	view := m.View()
	if !strings.Contains(view, `Project "refused" refused: change it (p).`) || strings.Contains(view, "Credentials rejected") {
		t.Errorf("the notice does not blame the project:\n%s", view)
	}

	m = pressKeys(retype(pressKeys(m, "p"), "alpha"), "enter")

	wantGated(t, m, false)
}

// A first run that a refused project stopped goes on to the agent list.
func TestAnAcceptedProjectResumesTheFirstRun(t *testing.T) {
	cfg := (&projectGateway{}).chooser(config.Project{Name: "refused"})
	cfg.Saved.Harness, cfg.Saved.Model = "", ""
	m := start(cfg)

	m = pressKeys(retype(pressKeys(m, "p"), "alpha"), "enter")

	if m.phase != phaseHarness || m.chosen.Project != alpha {
		t.Errorf("phase %d, project %+v", m.phase, m.chosen.Project)
	}
}

// While the gateway is asked again, the row stays and Start is not highlighted.
func TestChoosingNoProjectKeepsTheHighlight(t *testing.T) {
	cfg := (&projectGateway{}).chooser(config.Project{})
	cfg.CheckGateway = func(context.Context, string, string, config.Project) Gateway {
		return Gateway{Status: GatewayAccepted, SSO: true}
	}
	m := pressKeys(retype(pressKeys(start(cfg), "p"), "alpha"), "enter", "p", "up", "up")

	next, _ := m.Update(keyMsg("enter"))

	m = next.(chooserModel)
	if m.gateway.Status != GatewayChecking || !m.showsProjectRow() || m.currentSummaryAction() != summaryActionProject {
		t.Errorf("status %d, highlighted %d:\n%s", m.gateway.Status, m.currentSummaryAction(), m.View())
	}
}
