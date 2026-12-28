package tui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

// Gateway is what a gateway answers for a base URL and virtual key.
type Gateway struct {
	Rejected bool  // it refuses the credential, or the lack of one
	SSO      bool  // it offers Enterprise SSO
	Err      error // it could not be asked
}

type gatewayMsg struct {
	seq     int // check this answers; only the latest one counts
	gateway Gateway
}

// blocked reports that no agent can be started until the gateway accepts us.
func (m chooserModel) blocked() bool { return m.checking || m.gateway.Rejected }

// disabled reports a row that cannot be used now.
func (m chooserModel) disabled(row summaryRow) bool { return row.gated && m.blocked() }

// incomplete reports a first run that has no agent or model yet.
func (m chooserModel) incomplete() bool { return m.chosen.Harness == "" || m.chosen.Model == "" }

// setGateway changes what is blocked, and keeps the highlight on its row.
func (m chooserModel) setGateway(gateway Gateway, checking bool) chooserModel {
	action := m.currentSummaryAction()
	m.gateway, m.checking = gateway, checking
	m.summaryIdx = m.summaryIndexForAction(action)
	return m
}

// startCheck asks the gateway about the chosen URL and virtual key.
func (m chooserModel) startCheck() (chooserModel, tea.Cmd) {
	m.checkSeq++
	m = m.setGateway(Gateway{}, m.commands.checkGateway != nil && m.chosen.BaseURL != "")
	return m, m.checkCmd()
}

// checkCmd is the pending check, or nil.
func (m chooserModel) checkCmd() tea.Cmd {
	if !m.checking {
		return nil
	}
	return m.commands.checkGateway(m.checkSeq, m.chosen.BaseURL, m.chosen.VirtualKey)
}

// applyGateway records the answer of the latest check. A first run that a
// rejection left on the Ready screen resumes once the gateway no longer rejects.
func (m chooserModel) applyGateway(msg gatewayMsg) chooserModel {
	if msg.seq != m.checkSeq {
		return m
	}
	m = m.setGateway(msg.gateway, false)
	if m.incomplete() && !m.gateway.Rejected && m.phase == phaseSummary && m.editing == fieldNone {
		return m.open(phaseHarness)
	}
	return m.leaveRejected()
}

// leaveRejected shows the Ready screen in place of a screen that chooses an
// agent, when the gateway rejects us.
func (m chooserModel) leaveRejected() chooserModel {
	if !m.gateway.Rejected {
		return m
	}
	switch m.phase {
	case phaseHarness, phaseModel, phaseClaudeModels, phaseWorktree:
		m.returnTo = phaseSummary
		m = m.closeField(fieldWorktree).closePicker(phaseSummary)
	}
	return m
}

// gatewayNotice says why agents cannot start, or that the gateway was not checked.
func (m chooserModel) gatewayNotice(st chooserStyles) string {
	switch {
	case m.checking:
		return st.hint.Render("Checking the gateway...")
	case m.gateway.Rejected:
		ways := []string{"add a virtual key (v)"}
		if m.enterpriseSSOVisible() {
			ways = append(ways, "sign in (a)")
		}
		return st.warnStyle.Render("The gateway rejects these credentials: " + strings.Join(ways, " or ") + ".")
	case m.gateway.Err != nil:
		return renderWrapped(st.warnStyle, "Could not check the gateway: "+m.gateway.Err.Error(), m.screenWidth())
	}
	return ""
}
