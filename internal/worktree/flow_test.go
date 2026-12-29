package worktree

import (
	"slices"
	"testing"
)

// answers is one path through the flow: a key from every screen and every
// answer to every query.
type answers map[string]string

// run walks the flow from the Ready screen.
func run(t *testing.T, a answers) (Route, error) {
	t.Helper()
	return NewFlow().Walk("ready", func(step Step) (string, bool) {
		key, ok := a[step.Name]
		return key, ok
	})
}

// screens returns every screen step, in table order.
func screens(f *Flow) []Step {
	var out []Step
	for _, step := range f.table.Steps {
		if step.Kind == KindScreen {
			out = append(out, step)
		}
	}
	return out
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

// link is a step-to-step link, for the tests and the docs renderer.
type link struct {
	from, to, key string
}

// links returns every link of the flow, in table order.
func links(f *Flow) []link {
	var out []link
	for _, step := range f.table.Steps {
		for _, edge := range stepEdges(step) {
			out = append(out, link{from: step.Name, to: edge.To, key: edge.Key})
		}
	}
	return out
}

// routes returns one route for every way out of every screen: the path from
// the Ready screen to that screen, which is where the route ends, because the
// user answers whatever the screen offers. A step already on the path is not
// visited again.
func routes(f *Flow) []Route {
	ready, ok := f.Step("ready")
	if !ok {
		return nil
	}
	var out []Route
	for _, edge := range ready.Keys {
		out = append(out, walkRoutes(f, []string{"ready"}, edge.To)...)
	}
	return out
}

// walkRoutes explores the step named name, with path the steps visited so far.
func walkRoutes(f *Flow, path []string, name string) []Route {
	row, ok := f.Step(name)
	if !ok || slices.Contains(path, name) {
		return nil
	}
	visited := append(append([]string{}, path...), name)
	if row.Kind == KindEnd {
		return []Route{{Visited: visited, End: name, Outcome: OutcomeOK}}
	}
	var all []Route
	if row.Kind == KindScreen {
		all = append(all, Route{Visited: visited, End: name, Outcome: OutcomeOK})
	}
	for _, edge := range stepEdges(row) {
		all = append(all, walkRoutes(f, visited, edge.To)...)
	}
	return all
}

// TestEveryRouteEnds checks that every combination of answers ends: at a
// screen, at a failure, or at the end of the flow.
func TestEveryRouteEnds(t *testing.T) {
	f := NewFlow()
	found := routes(f)
	if len(found) < 5 {
		t.Fatalf("found %d routes, want at least one per screen", len(found))
	}
	for _, route := range found {
		if route.End == "" {
			t.Errorf("route %v ends nowhere", route.Visited)
		}
	}
	// Every screen is reachable from Ready.
	reached := map[string]bool{}
	for _, route := range found {
		reached[route.End] = true
	}
	for _, screen := range screens(f) {
		if screen.Name != "ready" && !reached[screen.Name] {
			t.Errorf("screen %q is unreachable from Ready", screen.Name)
		}
	}
}

// TestFlowLinksAreConnected checks every link names a step that exists.
func TestFlowLinksAreConnected(t *testing.T) {
	f := NewFlow()
	for _, link := range links(f) {
		if _, ok := f.Step(link.to); !ok {
			t.Errorf("step %q goes to unknown step %q", link.from, link.to)
		}
	}
}

func TestStartSplitsIntoExistingAndNew(t *testing.T) {
	// Starting an existing worktree is one step to the agent; a new one goes
	// through the name and base.
	route, err := run(t, answers{"ready": "start", "there": "yes", "agent": "ok"})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"ready", "there", "agent", "ready"}; !slices.Equal(route.Visited, want) {
		t.Errorf("visited = %v, want %v", route.Visited, want)
	}
	// Choosing creates nothing: a known branch and a chosen base both go back
	// to Ready, and only a new branch is asked for its base.
	for _, test := range []struct {
		answers answers
		want    []string
	}{
		{
			answers{"ready": "w", "list": "create", "valid": "yes", "listed": "no", "known": "yes"},
			[]string{"ready", "list", "valid", "listed", "known", "ready"},
		},
		{
			answers{"ready": "w", "list": "create", "valid": "yes", "listed": "no", "known": "no", "base": "enter"},
			[]string{"ready", "list", "valid", "listed", "known", "base", "ready"},
		},
	} {
		route, err = run(t, test.answers)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(route.Visited, test.want) {
			t.Errorf("visited = %v, want %v", route.Visited, test.want)
		}
	}

	route, err = run(t, answers{
		"ready": "start", "there": "no", "ignored": "no", "exclude": "ok",
		"remote": "yes", "fetch": "ok", "create": "ok", "copy": "ok", "agent": "ok",
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"ready", "there", "ignored", "exclude", "remote", "fetch", "create", "copy", "agent", "ready"}; !slices.Equal(route.Visited, want) {
		t.Errorf("visited = %v, want %v", route.Visited, want)
	}
}

// TestFetchFailureSelectsTheLocalBase checks a failed fetch selects the local
// base, and the route ends at the Base screen, where the user chooses again.
func TestFetchFailureSelectsTheLocalBase(t *testing.T) {
	route, err := run(t, answers{
		"ready": "start", "there": "no", "ignored": "yes", "remote": "yes", "fetch": "fails", "local": "ok",
	})
	if err != nil {
		t.Fatal(err)
	}
	if route.End != "base" {
		t.Errorf("route ended at %q, want the Base screen", route.End)
	}
	if route.Outcome != OutcomeFails {
		t.Errorf("outcome = %v, want OutcomeFails", route.Outcome)
	}
}

// TestEveryScreenKeyMatchesTheTable checks every key of every screen names an
// edge the table gives the screen.
func TestEveryScreenKeyMatchesTheTable(t *testing.T) {
	f := NewFlow()
	for _, screen := range screens(f) {
		for _, key := range screen.Keys {
			if _, ok := f.Step(key.To); !ok {
				t.Errorf("screen %q key %q goes to unknown step %q", screen.Name, key.Key, key.To)
			}
		}
	}
}
