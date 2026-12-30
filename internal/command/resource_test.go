package command

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/maximhq/bifrost/cli/internal/operations"
)

// TestMergeResourcesPanicsOnDuplicateName keeps one part of the registry from
// silently replacing an entry of the other.
func TestMergeResourcesPanicsOnDuplicateName(t *testing.T) {
	part := map[string]resourceDescriptor{"models": {}}
	defer func() {
		if got := fmt.Sprint(recover()); !strings.Contains(got, `"models"`) {
			t.Fatalf("panic = %s, want one naming the duplicate", got)
		}
	}()
	mergeResources(part, part)
}

func TestBumpAllSkillsVersionSendsItsBody(t *testing.T) {
	var sent []string
	runner, _, _ := newTestRunner(t, testRoundTripFunc(func(request *http.Request) (*http.Response, error) {
		body, err := io.ReadAll(request.Body)
		if err != nil {
			return nil, err
		}
		sent = append(sent, request.Method+" "+request.URL.Path+" "+string(body))
		return jsonResponse(request, "{}"), nil
	}))
	if err := runner.Run(context.Background(), []string{"skills", "bump-all-version", "--body", `{"bump":"patch"}`}); err != nil {
		t.Fatal(err)
	}
	if want := []string{`PUT /api/skills/all/version {"bump":"patch"}`}; !slices.Equal(sent, want) {
		t.Fatalf("sent %q, want %q", sent, want)
	}
}

// The gateway rejects these requests without a body, so the CLI does not send them.
func TestResourceActionsRequireTheirBody(t *testing.T) {
	for _, command := range []string{
		"logs delete --yes",
		"mcp-logs delete --yes",
		"virtual-keys rotate-all --yes",
		"access-profiles propagate profile-1",
		"prompt-sessions commit session-1",
		"skills bump-all-version",
	} {
		t.Run(command, func(t *testing.T) {
			runner, _, _ := newTestRunner(t, testRoundTripFunc(func(request *http.Request) (*http.Response, error) {
				t.Errorf("sent %s %s", request.Method, request.URL.Path)
				return jsonResponse(request, "{}"), nil
			}))
			err := runner.Run(context.Background(), strings.Fields(command))
			if err == nil || !strings.Contains(err.Error(), "requires --body or --file") {
				t.Fatalf("error = %v, want a missing body", err)
			}
		})
	}
}

// A resource action asks for --yes exactly when `api call` does for the same route.
func TestResourceActionsAgreeWithCatalogOnDestructive(t *testing.T) {
	route := func(method, path string) string { return method + " " + normalizeRouteParameters(path) }
	destructive := map[string]bool{}
	for _, operation := range operations.Catalog {
		destructive[route(operation.Method, operation.Path)] = operation.Destructive
	}
	for resource, descriptor := range resourceRegistry {
		for name, action := range descriptor.Actions {
			want, found := destructive[route(action.Method, action.Path)]
			if found && action.Destructive != want {
				t.Errorf("%s %s: Destructive = %t, catalog says %t", resource, name, action.Destructive, want)
			}
		}
	}
}
