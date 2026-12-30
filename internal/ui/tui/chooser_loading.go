package tui

import (
	"slices"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
)

type versionsMsg struct{ versions map[string]string } // by harness ID

type updateMsg struct{ version string } // empty when there is no update

// waiting reports whether a value on the screen has not arrived yet.
func (m chooserModel) waiting() bool {
	return m.gateway.Status == GatewayChecking || m.versionsPending
}

// spin starts the spinner while a value is awaited, unless it runs already.
// The plain layout has none: its terminals redraw badly.
func (m chooserModel) spin() (chooserModel, tea.Cmd) {
	if m.spinning || m.plainLayout || !m.waiting() {
		return m, nil
	}
	m.spinning = true
	return m, m.spinner.Tick
}

// applyTick draws the next frame, or stops the spinner once nothing is awaited.
func (m chooserModel) applyTick(msg spinner.TickMsg) (chooserModel, tea.Cmd) {
	if !m.waiting() {
		m.spinning = false
		return m, nil
	}
	var cmd tea.Cmd
	m.spinner, cmd = m.spinner.Update(msg)
	return m, cmd
}

// pendingMark stands for a value that has not arrived yet.
func (m chooserModel) pendingMark() string {
	if m.plainLayout {
		return "..."
	}
	return m.spinner.View()
}

// applyVersions fills in the agent versions.
func (m chooserModel) applyVersions(msg versionsMsg) chooserModel {
	m.versionsPending = false
	m.cfg.Harnesses = slices.Clone(m.cfg.Harnesses) // the caller's slice stays as it was
	for i := range m.cfg.Harnesses {
		if version := msg.versions[m.cfg.Harnesses[i].ID]; version != "" {
			m.cfg.Harnesses[i].Version = version
		}
	}
	return m
}
