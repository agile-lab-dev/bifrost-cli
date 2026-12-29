package worktree

import (
	"slices"
	"testing"
)

// answers is one path through the flow: a key from every screen and every
// answer to every query.
type answers = Answers

// run walks the flow from the Ready screen.
func run(t *testing.T, a answers) (Route, error) {
	t.Helper()
	return NewFlow().Run(a)
}

// TestEveryRouteEnds checks that every combination of answers ends: at a
// screen, at a failure, or at the end of the flow.
func TestEveryRouteEnds(t *testing.T) {
	f := NewFlow()
	routes := f.Routes()
	if len(routes) < 9 {
		t.Fatalf("found %d routes, want at least one per screen", len(routes))
	}
	for _, route := range routes {
		if !route.Ends() {
			t.Errorf("route %v ends nowhere", route.Visited)
		}
	}
	// Every screen is reachable from Ready.
	reached := map[string]bool{}
	for _, route := range routes {
		reached[route.End] = true
	}
	for _, screen := range f.Screens() {
		if screen.Name != "ready" && !reached[screen.Name] {
			t.Errorf("screen %q is unreachable from Ready", screen.Name)
		}
	}
}

// TestFlowLinksAreConnected checks every link names a step that exists.
func TestFlowLinksAreConnected(t *testing.T) {
	f := NewFlow()
	for _, link := range f.Links() {
		if _, ok := f.Step(link.To); !ok {
			t.Errorf("step %q goes to unknown step %q", link.From, link.To)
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
	// Choosing a new worktree goes back to the Ready screen with the new
	// worktree selected; starting it goes through the Start half.
	route, err = run(t, answers{
		"ready": "w", "list": "new", "name": "enter", "valid": "yes", "listed": "no", "known": "no",
		"base": "enter",
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"ready", "list", "name", "valid", "listed", "known", "base", "ready"}; !slices.Equal(route.Visited, want) {
		t.Errorf("visited = %v, want %v", route.Visited, want)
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

func TestEveryScreenKeyMatchesTheTable(t *testing.T) {
	f := NewFlow()
	for _, screen := range f.Screens() {
		for _, key := range screen.Keys {
			if _, ok := f.Step(key.To); !ok {
				t.Errorf("screen %q key %q goes to unknown step %q", screen.Name, key.Key, key.To)
			}
		}
	}
}
