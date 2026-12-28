package tui

import "slices"

// readiness is where a prerequisite stands.
type readiness int

const (
	met     readiness = iota
	pending           // not known yet
	unmet             // failed; the user has to act
)

// prerequisite is a condition a Ready row needs before it can be used.
type prerequisite struct {
	check func(chooserModel) readiness
	// notice is written under the rows; empty when there is nothing to say.
	notice func(chooserModel, chooserStyles) string
}

// readiness is where the least ready prerequisite of row stands.
func (m chooserModel) readiness(row summaryRow) readiness {
	worst := met
	for _, p := range row.requires {
		worst = max(worst, p.check(m))
	}
	return worst
}

// disabled reports a row with a prerequisite that is not met.
func (m chooserModel) disabled(row summaryRow) bool { return m.readiness(row) != met }

// enabled reports whether the screen shows the row of action and it can be used.
func (m chooserModel) enabled(action summaryAction) bool {
	return slices.ContainsFunc(m.visibleRows(), func(row summaryRow) bool {
		return row.action == action && !m.disabled(row)
	})
}

// notices are what the prerequisites of the visible rows have to say, once each.
func (m chooserModel) notices(st chooserStyles) []string {
	var notices []string
	for _, row := range m.visibleRows() {
		for _, p := range row.requires {
			if notice := p.notice(m, st); notice != "" && !slices.Contains(notices, notice) {
				notices = append(notices, notice)
			}
		}
	}
	return notices
}
