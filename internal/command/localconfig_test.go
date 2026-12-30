package command

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/maximhq/bifrost/cli/internal/config"
	"github.com/maximhq/bifrost/cli/internal/secrets"
)

// signedInStore holds an Enterprise SSO session and a virtual key.
func signedInStore(store memorySecretStore) {
	for _, kind := range secrets.Kinds() {
		if kind != secrets.SessionToken && kind != secrets.ManagementKey {
			store["test:"+string(kind)] = "stored-" + string(kind)
		}
	}
}

func savedBaseURL(t *testing.T, runner *Runner) string {
	t.Helper()
	state, err := config.LoadState(runner.StatePath)
	if err != nil {
		t.Fatal(err)
	}
	return state.ProfileByID("test").BaseURL
}

// The session belongs to the gateway that issued it: a new URL must not get it,
// not even as the target of the logout.
func TestConfigSetBaseURLSignsOutAtTheOldGateway(t *testing.T) {
	for name, test := range map[string]struct {
		global  []string
		status  int
		warning string
	}{
		"revoked":           {status: http.StatusOK},
		"URL override":      {global: []string{"--context", "test", "--base-url", "https://other.example"}, status: http.StatusOK},
		"revocation failed": {status: http.StatusInternalServerError, warning: "warning: "},
	} {
		t.Run(name, func(t *testing.T) {
			var requests []string
			runner, _, store := newTestRunner(t, testRoundTripFunc(func(request *http.Request) (*http.Response, error) {
				requests = append(requests, request.URL.String()+" "+request.Header.Get("Authorization"))
				response := jsonResponse(request, "{}")
				response.StatusCode = test.status
				return response, nil
			}))
			errOut := &strings.Builder{}
			runner.ErrOut = errOut
			signedInStore(store)

			args := append(test.global, "config", "set", "base-url", "https://new.example/")
			if err := runner.Run(context.Background(), args); err != nil {
				t.Fatal(err)
			}
			want := "https://gateway.example/api/agent/auth/logout Bearer stored-agent-token"
			if len(requests) != 1 || requests[0] != want {
				t.Errorf("requests = %q, want %q", requests, want)
			}
			if got := savedBaseURL(t, runner); got != "https://new.example" {
				t.Errorf("saved base URL = %q", got)
			}
			if store["test:virtual-key"] == "" {
				t.Error("the virtual key was removed")
			}
			for key, value := range store {
				if strings.HasPrefix(key, "test:agent-") && value != "" {
					t.Errorf("%s was kept", key)
				}
			}
			if got := errOut.String(); (test.warning == "") != (got == "") || !strings.HasPrefix(got, test.warning) {
				t.Errorf("stderr = %q, want prefix %q", got, test.warning)
			}
		})
	}
}

func TestConfigSetSameBaseURLKeepsTheSession(t *testing.T) {
	runner, _, store := newTestRunner(t, testRoundTripFunc(func(request *http.Request) (*http.Response, error) {
		t.Errorf("sent a request to %s", request.URL)
		return jsonResponse(request, "{}"), nil
	}))
	signedInStore(store)
	if err := runner.Run(context.Background(), []string{"config", "set", "base-url", "https://gateway.example/"}); err != nil {
		t.Fatal(err)
	}
	if store["test:agent-token"] == "" {
		t.Error("the session was removed")
	}
}

type undeletableStore struct{ memorySecretStore }

func (undeletableStore) Delete(string, secrets.Kind) error {
	return errors.New("keyring delete failed")
}

func TestConfigSetBaseURLKeepsTheURLWhenTheSessionStays(t *testing.T) {
	runner, _, store := newTestRunner(t, testRoundTripFunc(func(request *http.Request) (*http.Response, error) {
		return jsonResponse(request, "{}"), nil
	}))
	signedInStore(store)
	runner.Secrets = undeletableStore{store}
	err := runner.Run(context.Background(), []string{"config", "set", "base-url", "https://new.example"})
	if err == nil || !strings.Contains(err.Error(), "keyring delete failed") {
		t.Fatalf("error = %v", err)
	}
	if got := savedBaseURL(t, runner); got != "https://gateway.example" {
		t.Errorf("saved base URL = %q", got)
	}
}

func TestConfigSetInvalidBaseURLKeepsTheSession(t *testing.T) {
	for _, baseURL := range []string{"new.example", "/"} {
		t.Run(baseURL, func(t *testing.T) {
			runner, _, store := newTestRunner(t, testRoundTripFunc(func(request *http.Request) (*http.Response, error) {
				t.Errorf("sent a request to %s", request.URL)
				return jsonResponse(request, "{}"), nil
			}))
			signedInStore(store)
			if err := runner.Run(context.Background(), []string{"config", "set", "base-url", baseURL}); err == nil {
				t.Error("the URL was accepted")
			}
			if store["test:agent-token"] == "" {
				t.Error("the session was removed")
			}
			if got := savedBaseURL(t, runner); got != "https://gateway.example" {
				t.Errorf("saved base URL = %q", got)
			}
		})
	}
}
