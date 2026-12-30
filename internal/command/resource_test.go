package command

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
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

// The gateway rejects these requests without a body, so the CLI does not send them.
func TestResourceActionsRequireTheirBody(t *testing.T) {
	for _, command := range []string{
		"logs delete --yes",
		"mcp-logs delete --yes",
		"virtual-keys rotate-all --yes",
		"access-profiles propagate profile-1",
		"prompt-sessions commit session-1",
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
