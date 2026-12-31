package app

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/maximhq/bifrost/cli/internal/config"
	"github.com/maximhq/bifrost/cli/internal/envvar"
	"github.com/maximhq/bifrost/cli/internal/secrets"
)

type testSessionStore map[string]string

func (store testSessionStore) Get(profileID string, kind secrets.Kind) (string, error) {
	return store[profileID+":"+string(kind)], nil
}

func (store testSessionStore) Set(profileID string, kind secrets.Kind, value string) error {
	store[profileID+":"+string(kind)] = value
	return nil
}

func (store testSessionStore) Delete(profileID string, kind secrets.Kind) error {
	delete(store, profileID+":"+string(kind))
	return nil
}

type failingDeleteSessionStore struct {
	testSessionStore
}

func (store failingDeleteSessionStore) Delete(string, secrets.Kind) error {
	return errors.New("keyring delete failed")
}

// testLauncher is the launcher of context "test" at baseURL.
func testLauncher(a *App, baseURL string) *launcher {
	return &launcher{app: a, profile: &config.Profile{ID: "test", BaseURL: baseURL}}
}

// Without a keyring, an exported virtual key is enough.
func TestCredentialsIgnoreAnUnreadableSessionWithAnExportedKey(t *testing.T) {
	t.Setenv(envvar.VirtualKey, "sk-bf-env")
	application := New(io.Discard, io.Discard, Options{})
	application.sessionStore = failingGetSessionStore{kind: secrets.AgentToken}
	l := testLauncher(application, "https://gateway.example")
	l.overrides.exported = true

	if _, err := l.credentialsFor("https://gateway.example", "sk-bf-env"); err != nil {
		t.Fatal(err)
	}
}

type testRoundTripper func(*http.Request) (*http.Response, error)

func (roundTrip testRoundTripper) RoundTrip(request *http.Request) (*http.Response, error) {
	return roundTrip(request)
}

func TestEnterpriseSSOAvailableRequiresGatewayCapability(t *testing.T) {
	tests := []struct {
		name       string
		statusCode int
		body       string
		want       bool
	}{
		{name: "enabled", statusCode: http.StatusOK, body: `{"idp_configured":true}`, want: true},
		{name: "disabled", statusCode: http.StatusOK, body: `{"idp_configured":false}`, want: false},
		{name: "endpoint unavailable", statusCode: http.StatusNotFound, body: `404 - File not found`, want: false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			application := New(io.Discard, io.Discard, Options{Version: "test"})
			application.httpClient = &http.Client{Transport: testRoundTripper(func(request *http.Request) (*http.Response, error) {
				if request.URL.Path != "/api/agent/auth/status" {
					t.Fatalf("status request path = %q", request.URL.Path)
				}
				return &http.Response{
					StatusCode: test.statusCode,
					Header:     http.Header{"Content-Type": {"application/json"}},
					Body:       io.NopCloser(strings.NewReader(test.body)),
					Request:    request,
				}, nil
			})}

			if got, answered := application.enterpriseSSOAvailable(context.Background(), "https://gateway.example"); got != test.want || !answered {
				t.Fatalf("enterpriseSSOAvailable() = %v, answered %v, want %v", got, answered, test.want)
			}
		})
	}
}

func TestListModelsUsesEnterpriseAgentSession(t *testing.T) {
	store := testSessionStore{
		"test:agent-token":          "ck-bf-agent-test",
		"test:agent-virtual-key-id": "vk-assigned",
	}
	application := New(io.Discard, io.Discard, Options{Version: "test"})
	application.statePath = t.TempDir() + "/state.json"
	application.sessionStore = store
	application.httpClient = &http.Client{Transport: testRoundTripper(func(request *http.Request) (*http.Response, error) {
		if got := request.Header.Get("Authorization"); got != "Bearer ck-bf-agent-test" {
			t.Fatalf("Authorization = %q", got)
		}
		if got := request.Header.Get("x-bf-agent-vk-id"); got != "vk-assigned" {
			t.Fatalf("selected virtual key header = %q", got)
		}
		return &http.Response{
			StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"application/json"}},
			Body: io.NopCloser(strings.NewReader(`{"data":[{"id":"z-model"},{"id":"a-model"}]}`)), Request: request,
		}, nil
	})}

	models, err := testLauncher(application, "https://gateway.example").listModels(context.Background(), "https://gateway.example", "", config.Project{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(models, ",") != "a-model,z-model" {
		t.Fatalf("models = %#v", models)
	}
}

// TestListModelsDoesNotSendAgentTokenToUntrustedBaseURL verifies the live
// Enterprise SSO bearer token is only attached when the requested base URL
// matches the profile's configured (trusted) base URL, not an edited or
// typo'd one the user has not yet confirmed (CWE-522).
func TestListModelsDoesNotSendAgentTokenToUntrustedBaseURL(t *testing.T) {
	store := testSessionStore{
		"test:agent-token":          "ck-bf-agent-test",
		"test:agent-virtual-key-id": "vk-assigned",
	}
	application := New(io.Discard, io.Discard, Options{Version: "test"})
	application.statePath = t.TempDir() + "/state.json"
	application.sessionStore = store
	application.httpClient = &http.Client{Transport: testRoundTripper(func(request *http.Request) (*http.Response, error) {
		if got := request.Header.Get("Authorization"); got != "" {
			t.Fatalf("Authorization = %q, want no agent bearer sent to an untrusted base URL", got)
		}
		if got := request.Header.Get("x-bf-agent-vk-id"); got != "" {
			t.Fatalf("selected virtual key header = %q, want empty", got)
		}
		return &http.Response{
			StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"application/json"}},
			Body: io.NopCloser(strings.NewReader(`{"data":[]}`)), Request: request,
		}, nil
	})}

	if _, err := testLauncher(application, "https://gateway.example").listModels(context.Background(), "https://typo-gateway.example", "sk-bf-vk", config.Project{}); err != nil {
		t.Fatal(err)
	}
}

func TestUpdateProfileBaseURLRevokesAndClearsEnterpriseSession(t *testing.T) {
	store := testSessionStore{
		"test:agent-token":          "ck-bf-agent-test",
		"test:agent-refresh-token":  "refresh-test",
		"test:agent-user":           `{"email":"developer@example.com"}`,
		"test:agent-virtual-key-id": "vk-assigned",
	}
	application := New(io.Discard, io.Discard, Options{Version: "test"})
	application.statePath = t.TempDir() + "/state.json"
	application.sessionStore = store
	application.httpClient = &http.Client{Transport: testRoundTripper(func(request *http.Request) (*http.Response, error) {
		switch request.URL.Path {
		case "/api/agent/auth/logout":
			if request.URL.Host != "old-gateway.example" {
				t.Fatalf("logout destination = %s", request.URL)
			}
			if got := request.Header.Get("Authorization"); got != "Bearer ck-bf-agent-test" {
				t.Fatalf("logout authorization = %q", got)
			}
			return &http.Response{
				StatusCode: http.StatusOK, Header: make(http.Header),
				Body: io.NopCloser(strings.NewReader(`{}`)), Request: request,
			}, nil
		case "/v1/models":
			if request.URL.Host != "new-gateway.example" {
				t.Fatalf("model destination = %s", request.URL)
			}
			if got := request.Header.Get("Authorization"); got != "" {
				t.Fatalf("restarted model authorization = %q, want empty", got)
			}
			if got := request.Header.Get("x-bf-agent-vk-id"); got != "" {
				t.Fatalf("restarted selected virtual key = %q, want empty", got)
			}
			return &http.Response{
				StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"application/json"}},
				Body: io.NopCloser(strings.NewReader(`{"data":[]}`)), Request: request,
			}, nil
		default:
			t.Fatalf("unexpected request to %s", request.URL)
			return nil, nil
		}
	})}
	profile := &config.Profile{ID: "test", BaseURL: "https://old-gateway.example"}

	if err := application.updateProfileBaseURL(context.Background(), profile, "https://new-gateway.example"); err != nil {
		t.Fatal(err)
	}
	if profile.BaseURL != "https://new-gateway.example" {
		t.Fatalf("base URL = %q", profile.BaseURL)
	}
	for _, kind := range []secrets.Kind{
		secrets.AgentToken, secrets.AgentRefreshToken, secrets.AgentUser, secrets.AgentVirtualKeyID,
	} {
		if got := store["test:"+string(kind)]; got != "" {
			t.Fatalf("%s was retained after origin change", kind)
		}
	}

	state := &config.State{
		Profiles: []config.Profile{*profile}, LastProfileID: profile.ID,
		Selections: map[string]config.Selection{},
	}
	if err := config.SaveState(application.statePath, state); err != nil {
		t.Fatal(err)
	}
	reloaded, err := config.LoadState(application.statePath)
	if err != nil {
		t.Fatal(err)
	}
	reloadedProfile := reloaded.ProfileByID("test")
	if reloadedProfile == nil || reloadedProfile.BaseURL != "https://new-gateway.example" {
		t.Fatalf("reloaded profile = %#v", reloadedProfile)
	}
	if _, err := testLauncher(application, reloadedProfile.BaseURL).listModels(context.Background(), reloadedProfile.BaseURL, "", config.Project{}); err != nil {
		t.Fatal(err)
	}
}

func TestUpdateProfileBaseURLDoesNotTrustNewOriginWhenSessionClearFails(t *testing.T) {
	store := failingDeleteSessionStore{testSessionStore: testSessionStore{
		"test:agent-token": "ck-bf-agent-test",
	}}
	application := New(io.Discard, io.Discard, Options{Version: "test"})
	application.sessionStore = store
	application.httpClient = &http.Client{Transport: testRoundTripper(func(request *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK, Header: make(http.Header),
			Body: io.NopCloser(strings.NewReader(`{}`)), Request: request,
		}, nil
	})}
	profile := &config.Profile{ID: "test", BaseURL: "https://old-gateway.example"}

	err := application.updateProfileBaseURL(context.Background(), profile, "https://new-gateway.example")
	if err == nil || !strings.Contains(err.Error(), "keyring delete failed") {
		t.Fatalf("update error = %v", err)
	}
	if profile.BaseURL != "https://old-gateway.example" {
		t.Fatalf("base URL changed despite retained session: %q", profile.BaseURL)
	}
}
