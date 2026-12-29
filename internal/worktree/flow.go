// Package worktree runs the launcher's worktree flow: a table of steps that
// both the interactive chooser and the command line walk.
package worktree

import (
	"fmt"
)

// StepKind is what a step does.
type StepKind int

const (
	// KindScreen asks the user to pick a key.
	KindScreen StepKind = iota
	// KindQuery asks a yes/no question.
	KindQuery
	// KindAction runs a Go function or a git command.
	KindAction
	// KindEnd ends the flow.
	KindEnd
)

// Outcome is how a step ended.
type Outcome int

const (
	// OutcomeOK is success.
	OutcomeOK Outcome = iota
	// OutcomeFails is a failure of the step.
	OutcomeFails
)

// Edge is one way out of a step: a screen key, a query answer or an outcome.
type Edge struct {
	Key string
	To  string
}

// Step is one row of the flow table.
type Step struct {
	Name  string
	Kind  StepKind
	Title string // the screen title, or what the step asks
	Keys  []Edge // screens only
	Yes   string // queries only
	No    string // queries only
	OK    string // actions only
	Fails string // actions only
}

// Table is the flow, from the Ready screen to the agent.
type Table struct {
	Steps []Step
}

// Flow is the flow table.
type Flow struct {
	table Table
}

// NewFlow returns the flow table.
func NewFlow() *Flow {
	return &Flow{table: defaultTable()}
}

// Step returns the step with that name.
func (f *Flow) Step(name string) (Step, bool) {
	for _, step := range f.table.Steps {
		if step.Name == name {
			return step, true
		}
	}
	return Step{}, false
}

// Route is one path through the flow: the steps visited, and where it ended.
type Route struct {
	Visited []string
	End     string // the step the route ended at
	Outcome Outcome
}

// Walk executes the flow from the step named start. resolve answers each
// step: the key of the edge to take for a screen, yes or no for a query, ok
// or fails for an action. A step answered with ok false ends the route there,
// before it runs: the caller takes over. A key that is no way out of the
// step, or a step the table does not have, is an error.
func (f *Flow) Walk(start string, resolve func(step Step) (key string, ok bool)) (Route, error) {
	route := Route{}
	seen := map[string]bool{}
	for name := start; name != ""; {
		if seen[name] {
			route.Visited = append(route.Visited, name)
			route.End = name // back at a step already visited: the route ends there
			return route, nil
		}
		seen[name] = true
		step, ok := f.Step(name)
		if !ok {
			return route, fmt.Errorf("unknown step %q", name)
		}
		route.Visited = append(route.Visited, name)
		if step.Kind == KindEnd {
			route.End = name
			return route, nil
		}
		key, answered := resolve(step)
		if !answered {
			route.End = name
			return route, nil
		}
		var edges []Edge
		switch step.Kind {
		case KindScreen:
			edges = step.Keys
		case KindQuery:
			edges = []Edge{{Key: "yes", To: step.Yes}, {Key: "no", To: step.No}}
		case KindAction:
			edges = []Edge{{Key: "ok", To: step.OK}, {Key: "fails", To: step.Fails}}
			if key == "fails" {
				route.Outcome = OutcomeFails
			}
		}
		to, ok := edgeTarget(edges, key)
		if !ok {
			return route, fmt.Errorf("step %q has no way out %q", name, key)
		}
		name = to
	}
	return route, nil
}

// edgeTarget returns the target of the edge with key.
func edgeTarget(edges []Edge, key string) (string, bool) {
	for _, edge := range edges {
		if edge.Key == key {
			return edge.To, true
		}
	}
	return "", false
}
