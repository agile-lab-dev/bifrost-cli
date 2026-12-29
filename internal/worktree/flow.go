// Package worktree runs the launcher's worktree flow: a table of steps that
// both the interactive chooser and the command line walk.
package worktree

import (
	"fmt"
	"slices"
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

// Link is a step-to-step link, for tests and the renderer.
type Link struct {
	From, To string
	Key      string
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

// Screens returns every screen step, in table order.
func (f *Flow) Screens() []Step {
	var screens []Step
	for _, step := range f.table.Steps {
		if step.Kind == KindScreen {
			screens = append(screens, step)
		}
	}
	return screens
}

// Links returns every link of the flow, in table order.
func (f *Flow) Links() []Link {
	var links []Link
	for _, step := range f.table.Steps {
		for _, edge := range stepEdges(step) {
			links = append(links, Link{From: step.Name, To: edge.To, Key: edge.Key})
		}
	}
	return links
}

// stepEdges returns the outgoing edges of a step.
func stepEdges(step Step) []Edge {
	switch step.Kind {
	case KindScreen:
		return step.Keys
	case KindQuery:
		return []Edge{{Key: "yes", To: step.Yes}, {Key: "no", To: step.No}}
	case KindAction:
		return []Edge{{Key: "ok", To: step.OK}, {Key: "fails", To: step.Fails}}
	}
	return nil
}

// Route is one path through the flow: the steps visited, and where it ended.
type Route struct {
	Visited []string
	End     string // the step the route ended at
	Outcome Outcome
}

// Ends reports whether the route is complete.
func (r Route) Ends() bool { return r.End != "" }

// Answers is one path through the flow: a key for every screen, an answer for
// every query and an outcome for every action.
type Answers map[string]string

// Routes returns one route for every way out of every screen: the path from
// the Ready screen to that screen, which is where the route ends, because the
// user answers whatever the screen offers. A step already on the path is not
// visited again.
func (f *Flow) Routes() []Route {
	ready, ok := f.Step("ready")
	if !ok {
		return nil
	}
	var routes []Route
	for _, edge := range ready.Keys {
		path := []string{"ready"}
		routes = append(routes, f.walk(path, edge.To)...)
	}
	return routes
}

// walk explores the step named name, with path the steps visited so far.
func (f *Flow) walk(path []string, name string) []Route {
	row, ok := f.Step(name)
	if !ok || slices.Contains(path, name) {
		return nil
	}
	visited := append(append([]string{}, path...), name)
	switch row.Kind {
	case KindEnd:
		return []Route{{Visited: visited, End: name, Outcome: OutcomeOK}}
	case KindScreen:
		all := []Route{{Visited: visited, End: name, Outcome: OutcomeOK}}
		for i := range stepEdges(row) {
			all = append(all, f.walk(visited, stepEdges(row)[i].To)...)
		}
		return all
	}
	var all []Route
	for i := range stepEdges(row) {
		all = append(all, f.walk(visited, stepEdges(row)[i].To)...)
	}
	return all
}

// Run walks the flow from the Ready screen.
func (f *Flow) Run(a Answers) (Route, error) {
	route := Route{}
	seen := map[string]bool{}
	for name := "ready"; name != ""; {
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
		switch step.Kind {
		case KindEnd:
			route.End = name
			return route, nil
		case KindScreen:
			key, answered := a[name]
			if !answered {
				route.End = name
				return route, nil
			}
			to, ok := edgeTarget(step.Keys, key)
			if !ok {
				return route, fmt.Errorf("screen %q has no key %q", name, key)
			}
			name = to
		case KindQuery:
			switch a[name] {
			case "yes":
				name = step.Yes
			case "no":
				name = step.No
			default:
				return route, fmt.Errorf("query %q has no answer", name)
			}
		case KindAction:
			switch a[name] {
			case "ok":
				route.Outcome = OutcomeOK
				name = step.OK
			case "fails":
				route.Outcome = OutcomeFails
				name = step.Fails
			default:
				return route, fmt.Errorf("action %q has no outcome", name)
			}
		}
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
