package tui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/maximhq/bifrost/cli/internal/config"
)

// projectOption is a row of the project picker. The typed value is either an ID
// or a name; without one, only projectNone is offered.
type projectOption int

const (
	projectNone projectOption = iota
	projectByID
	projectByName
)

// showsProjectRow keeps projects away from gateways without Enterprise SSO,
// unless one is configured.
func (m chooserModel) showsProjectRow() bool {
	return m.cfg.ProjectConfigured || m.chosen.Project != (config.Project{}) || m.enterpriseSSOVisible()
}

// projectSummary is the project and where it comes from.
func (m chooserModel) projectSummary(st chooserStyles) string {
	_, value := m.chosen.Project.Header()
	if value == "" {
		return "none"
	}
	source := m.projectSource()
	if source != "" {
		source = st.hint.Render("  from " + source)
	}
	room := m.screenWidth() - m.panelLeft() - valueColumn - lipgloss.Width(source)
	return ansi.Truncate(value, max(1, room), "…") + source
}

// projectSource names the flag or file behind the project, until one is chosen.
func (m chooserModel) projectSource() string {
	if m.chosen.Project != m.saved.Project {
		return ""
	}
	return m.cfg.Sources.Project
}

// openProjectPicker shows the picker over the Ready screen, filled with the
// current project.
func (m chooserModel) openProjectPicker() (chooserModel, tea.Cmd) {
	m.returnTo, m.phase = phaseSummary, phaseProject
	m.loading, m.loadErr = false, ""
	m.fetchSeq++ // an answer to an earlier picker is stale
	option := projectNone
	switch {
	case m.chosen.Project.ID != "":
		option = projectByID
	case m.chosen.Project.Name != "":
		option = projectByName
	}
	m.projectIdx = int(option)
	m.projectInput.SetValue(m.chosen.Project.ID + m.chosen.Project.Name)
	m.projectInput.CursorEnd()
	return m, nil
}

// projectOptions are the rows the typed value offers.
func (m chooserModel) projectOptions() []projectOption {
	if strings.TrimSpace(m.projectInput.Value()) == "" {
		return []projectOption{projectNone}
	}
	return []projectOption{projectNone, projectByID, projectByName}
}

// typedProject is the project of the highlighted row.
func (m chooserModel) typedProject() config.Project {
	value := strings.TrimSpace(m.projectInput.Value())
	switch projectOption(m.projectIdx) {
	case projectByID:
		return config.Project{ID: value}
	case projectByName:
		return config.Project{Name: value}
	}
	return config.Project{}
}

// updateProjectPicker handles a key in the project picker. While the gateway
// checks a project, only esc works.
func (m chooserModel) updateProjectPicker(msg tea.KeyMsg) (chooserModel, tea.Cmd) {
	switch s := msg.String(); {
	case s == "esc":
		m.loading = false
		return m.step(phaseSummary), nil
	case m.loading:
		return m, nil
	case s == "up":
		m.projectIdx = wrap(m.projectIdx, -1, len(m.projectOptions()))
		return m, nil
	case s == "down":
		m.projectIdx = wrap(m.projectIdx, 1, len(m.projectOptions()))
		return m, nil
	case s == "enter":
		return m.pickProject()
	}
	var cmd tea.Cmd
	m.projectInput, cmd = m.projectInput.Update(msg)
	m.loadErr = ""
	switch {
	case len(m.projectOptions()) == 1:
		m.projectIdx = int(projectNone)
	case projectOption(m.projectIdx) == projectNone:
		m.projectIdx = int(projectByName)
	}
	return m, cmd
}

// pickProject takes no project at once, and asks the gateway about any other by
// listing its models.
func (m chooserModel) pickProject() (chooserModel, tea.Cmd) {
	project := m.typedProject()
	if project == (config.Project{}) {
		m.chosen.Project = project
		return m.step(phaseSummary), nil
	}
	if err := project.Validate(); err != nil {
		m.loadErr = err.Error()
		return m, nil
	}
	m.loading, m.loadErr = true, ""
	m.fetchSeq++
	return m, m.commands.fetchModels(m.fetchSeq, m.chosen.BaseURL, m.chosen.VirtualKey, project)
}

// applyProjectCheck chooses a project that the gateway accepts. A refusal keeps the picker open with the message.
func (m chooserModel) applyProjectCheck(msg modelsMsg) (chooserModel, tea.Cmd) {
	if !m.loading || msg.seq != m.fetchSeq {
		return m, nil
	}
	m.loading = false
	if msg.err != nil {
		m.loadErr = msg.err.Error()
		return m, nil
	}
	m.chosen.Project = msg.project
	m = m.step(phaseSummary)
	// The listing that just succeeded is what a check asks. Only a check still
	// pending has yet to say whether the gateway offers SSO.
	if m.gateway.Status == GatewayChecking {
		return m.recheck()
	}
	m.checkSeq++
	return m.applyGateway(gatewayMsg{seq: m.checkSeq, gateway: Gateway{Status: GatewayAccepted, SSO: m.gateway.SSO}})
}

// viewProjectPicker renders the project picker popup.
func (m chooserModel) viewProjectPicker(body *strings.Builder, st chooserStyles, w int) (title, footer string) {
	body.WriteString(m.projectInput.View() + "\n")
	if source := m.projectSource(); source != "" {
		body.WriteString(st.hint.Render("from "+source) + "\n")
	}
	body.WriteString("\n")
	value := strings.TrimSpace(m.projectInput.Value())
	for _, option := range m.projectOptions() {
		text := "none"
		switch option {
		case projectByID:
			text = `Use ID "` + value + `"`
		case projectByName:
			text = `Use name "` + value + `"`
		}
		cursor, style := listCursor(st, int(option) == m.projectIdx)
		body.WriteString(cursor + style.Render(text) + "\n")
	}
	note := "Projects cannot be listed yet: type an ID or a name."
	if m.loading {
		note = "checking the project..."
	}
	body.WriteString("\n" + st.hint.Render(note))
	title, leaving := m.popUpOrTitle(body, st, w, "Project")
	return title, st.hint.Render("type: edit  up/down: move  enter: select  esc: " + leaving)
}
