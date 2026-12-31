package tui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

// GatewayStatus is how far a gateway has accepted the caller.
type GatewayStatus int

// The statuses of a gateway check.
const (
	GatewayUnchecked      GatewayStatus = iota // nothing to ask, or no way to
	GatewayChecking                            // asked, not answered yet
	GatewayAccepted                            // it takes the credential, or needs none
	GatewayRejected                            // it refuses the credential, or the lack of one
	GatewayProjectRefused                      // it takes the credential, but not the project
	GatewayUnreachable                         // it could not be asked
)

// Gateway is what a gateway answers for a base URL and virtual key.
type Gateway struct {
	Status GatewayStatus
	SSO    bool  // it offers Enterprise SSO
	Err    error // why it is unreachable
}

type gatewayMsg struct {
	seq     int // check this answers; only the latest one counts
	gateway Gateway
}

// gatewayAccess requires a gateway that does not refuse the caller.
func gatewayAccess() prerequisite {
	return prerequisite{check: chooserModel.gatewayReadiness, notice: chooserModel.gatewayNotice}
}

func (m chooserModel) gatewayReadiness() readiness {
	switch m.gateway.Status {
	case GatewayChecking:
		return pending
	case GatewayRejected, GatewayProjectRefused:
		return unmet
	}
	return met
}

// incomplete reports a first run that has no agent or model yet.
func (m chooserModel) incomplete() bool { return m.chosen.Harness == "" || m.chosen.Model == "" }

// setGateway changes what is disabled, and keeps the highlight on its row.
func (m chooserModel) setGateway(gateway Gateway) chooserModel {
	action := m.currentSummaryAction()
	m.gateway = gateway
	m.summaryIdx = m.summaryIndexForAction(action)
	return m
}

// startCheck asks the gateway about the chosen URL and virtual key.
func (m chooserModel) startCheck() (chooserModel, tea.Cmd) {
	m.checkSeq++
	gateway := Gateway{SSO: m.gateway.SSO} // until the answer: a row that vanished would move the highlight
	if m.commands.checkGateway != nil && m.chosen.BaseURL != "" {
		gateway.Status = GatewayChecking
	}
	m = m.setGateway(gateway)
	return m, m.checkCmd()
}

// recheck starts a check, with the spinner that shows it.
func (m chooserModel) recheck() (chooserModel, tea.Cmd) {
	m, check := m.startCheck()
	m, tick := m.spin()
	return m, tea.Batch(check, tick)
}

// checkCmd is the pending check, or nil.
func (m chooserModel) checkCmd() tea.Cmd {
	if m.gateway.Status != GatewayChecking {
		return nil
	}
	return m.commands.checkGateway(m.checkSeq, m.chosen.BaseURL, m.chosen.VirtualKey, m.chosen.Project)
}

// applyGateway records the answer of the latest check. A first run that a
// rejection left on the Ready screen resumes once the gateway no longer rejects.
// A start that waited for the answer goes ahead, unless it is a rejection.
func (m chooserModel) applyGateway(msg gatewayMsg) (chooserModel, tea.Cmd) {
	if msg.seq != m.checkSeq {
		return m, nil
	}
	m = m.setGateway(msg.gateway)
	if m.startQueued {
		m.startQueued = false
		return m.performSummaryAction(summaryActionLaunch)
	}
	if m.incomplete() && m.gatewayReadiness() != unmet && m.phase == phaseSummary && m.editing == fieldNone {
		return m.open(phaseHarness), nil
	}
	return m.leaveRejected(), nil
}

// leaveRejected shows the Ready screen in place of a screen that chooses an
// agent, when the gateway rejects us.
func (m chooserModel) leaveRejected() chooserModel {
	if m.gatewayReadiness() != unmet {
		return m
	}
	switch m.phase {
	case phaseHarness, phaseModel, phaseClaudeModels:
		m.returnTo = phaseSummary
		m = m.closePicker(phaseSummary)
	}
	return m
}

// gatewayNotice says why agents cannot start, or that the gateway was not checked.
func (m chooserModel) gatewayNotice(st chooserStyles) string {
	switch m.gateway.Status {
	case GatewayRejected:
		ways := []string{"add a virtual key (v)"}
		if m.enterpriseSSOVisible() {
			ways = append(ways, "sign in (a)")
		}
		return m.panelText(st.warnStyle, "Credentials rejected: "+strings.Join(ways, " or ")+".")
	case GatewayProjectRefused:
		_, project := m.chosen.Project.Header()
		return m.panelText(st.warnStyle, `Project "`+project+`" refused: change it (p).`)
	case GatewayUnreachable:
		return m.panelText(st.warnStyle, "Could not check the gateway: "+m.gateway.Err.Error())
	}
	return ""
}
