package command

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/maximhq/bifrost/cli/internal/envvar"
	"github.com/maximhq/bifrost/cli/internal/secrets"
)

// expiryEntry is the stored keyring form of a token's expiry.
func expiryEntry(token string, left, sinceCheck time.Duration) string {
	now := time.Now()
	return fmt.Sprintf(`{"token_sha256":%q,"expires_at":%q,"checked_at":%q}`, sha256Hex([]byte(token)),
		now.Add(left).Format(time.RFC3339), now.Add(-sinceCheck).Format(time.RFC3339))
}

// Each case runs print-token twice; requests are those of both runs.
func TestPrintTokenAsksTheGatewayOnlyWhenNeeded(t *testing.T) {
	const old, fresh = "ck-bf-agent-old", "ck-bf-agent-new"
	const models, refresh = "/v1/models", "/api/agent/auth/refresh"
	for name, test := range map[string]struct {
		entry        string
		refreshFails bool
		token        string
		requests     []string
	}{
		"fresh":               {entry: expiryEntry(old, 10*time.Minute, time.Minute), token: old},
		"near expiry":         {entry: expiryEntry(old, time.Minute, time.Minute), token: fresh, requests: []string{refresh}},
		"early refresh fails": {entry: expiryEntry(old, time.Minute, time.Minute), refreshFails: true, token: old, requests: []string{refresh, models, refresh, models}},
		"check is old":        {entry: expiryEntry(old, time.Hour, 6*time.Minute), token: old, requests: []string{models}},
		"no entry":            {token: old, requests: []string{models, models}},
		"another token":       {entry: expiryEntry("ck-bf-agent-other", time.Hour, 0), token: old, requests: []string{models, models}},
	} {
		t.Run(name, func(t *testing.T) {
			var requests []string
			runner, out, secretStore := newTestRunner(t, testRoundTripFunc(func(request *http.Request) (*http.Response, error) {
				requests = append(requests, request.URL.Path)
				if request.URL.Path != refresh {
					return jsonResponse(request, `{"data":[]}`), nil
				}
				if test.refreshFails {
					response := jsonResponse(request, `{}`)
					response.StatusCode = http.StatusBadGateway
					return response, nil
				}
				return jsonResponse(request, `{"agent_access_token":"ck-bf-agent-new","refresh_token":"refresh-new","expires_in":3600}`), nil
			}))
			secretStore["test:agent-token"] = old
			secretStore["test:agent-refresh-token"] = "refresh-old"
			if test.entry != "" {
				secretStore["test:agent-token-expiry"] = test.entry
			}
			for range 2 {
				out.Reset()
				if err := runner.Run(context.Background(), []string{"auth", "print-token"}); err != nil {
					t.Fatal(err)
				}
				if got := out.String(); got != test.token+"\n" {
					t.Fatalf("stdout = %q", got)
				}
			}
			if !slices.Equal(requests, test.requests) {
				t.Fatalf("requests = %v, want %v", requests, test.requests)
			}
		})
	}
}

// lockedSecretStore is a memorySecretStore safe for concurrent runners.
type lockedSecretStore struct {
	mu     sync.Mutex
	values memorySecretStore
}

func (s *lockedSecretStore) Get(profileID string, kind secrets.Kind) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.values.Get(profileID, kind)
}

func (s *lockedSecretStore) Set(profileID string, kind secrets.Kind, value string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.values.Set(profileID, kind, value)
}

func (s *lockedSecretStore) Delete(profileID string, kind secrets.Kind) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.values.Delete(profileID, kind)
}

func TestConcurrentPrintTokenRefreshesOnce(t *testing.T) {
	var refreshes atomic.Int32
	runner, _, values := newTestRunner(t, testRoundTripFunc(func(request *http.Request) (*http.Response, error) {
		if request.URL.Path != "/api/agent/auth/refresh" {
			return jsonResponse(request, `{"data":[]}`), nil
		}
		refreshes.Add(1)
		return jsonResponse(request, `{"agent_access_token":"ck-bf-agent-new","refresh_token":"refresh-new","expires_in":3600}`), nil
	}))
	values["test:agent-token"] = "ck-bf-agent-old"
	values["test:agent-refresh-token"] = "refresh-old"
	values["test:agent-token-expiry"] = expiryEntry("ck-bf-agent-old", time.Minute, 0)
	runner.Secrets = &lockedSecretStore{values: values}

	var group sync.WaitGroup
	for range 2 {
		out := &bytes.Buffer{}
		process := *runner
		process.Out = out
		group.Go(func() {
			if err := process.Run(context.Background(), []string{"auth", "print-token"}); err != nil {
				t.Error(err)
			}
			if got := out.String(); got != "ck-bf-agent-new\n" {
				t.Errorf("stdout = %q", got)
			}
		})
	}
	group.Wait()
	if got := refreshes.Load(); got != 1 {
		t.Fatalf("refreshes = %d", got)
	}
}

func TestPrintTokenFallsBackToTheVirtualKey(t *testing.T) {
	runner, out, secretStore := newTestRunner(t, testRoundTripFunc(func(request *http.Request) (*http.Response, error) {
		t.Errorf("unexpected request to %s", request.URL.Path)
		return jsonResponse(request, `{}`), nil
	}))
	secretStore["test:virtual-key"] = "sk-bf-stored"
	if err := runner.Run(context.Background(), []string{"auth", "print-token"}); err == nil || out.Len() != 0 {
		t.Fatalf("without the flag: err = %v, stdout = %q", err, out.String())
	}
	if err := runner.Run(context.Background(), []string{"auth", "print-token", "--allow-virtual-key"}); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); got != "sk-bf-stored\n" {
		t.Fatalf("stdout = %q", got)
	}
}

// The command saved for an ad hoc gateway has no context, so the default
// context's key must not reach that gateway.
func TestPrintTokenWithoutContextIgnoresStoredKeys(t *testing.T) {
	runner, out, secretStore := newTestRunner(t, testRoundTripFunc(func(request *http.Request) (*http.Response, error) {
		t.Errorf("unexpected request to %s", request.URL.Path)
		return jsonResponse(request, `{}`), nil
	}))
	secretStore["test:virtual-key"] = "sk-bf-stored"
	t.Setenv(envvar.VirtualKey, "sk-bf-environment")
	if err := runner.Run(context.Background(), []string{"--context=", "--base-url=https://adhoc.example", "auth", "print-token", "--allow-virtual-key"}); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); got != "sk-bf-environment\n" {
		t.Fatalf("stdout = %q", got)
	}
}

func TestEndedSessionDoesNotFallBackToTheVirtualKey(t *testing.T) {
	runner, out, secretStore := newTestRunner(t, testRoundTripFunc(func(request *http.Request) (*http.Response, error) {
		response := jsonResponse(request, `{}`)
		response.StatusCode = http.StatusUnauthorized
		return response, nil
	}))
	secretStore["test:agent-token"] = "ck-bf-agent-old"
	secretStore["test:agent-refresh-token"] = "refresh-old"
	secretStore["test:virtual-key"] = "sk-bf-stored"
	err := runner.Run(context.Background(), []string{"auth", "print-token", "--allow-virtual-key"})
	if err == nil || !strings.Contains(err.Error(), "bifrost auth login") || out.Len() != 0 {
		t.Fatalf("err = %v, stdout = %q", err, out.String())
	}
}

func TestPrintTokenJSONFormat(t *testing.T) {
	const token = "ck-bf-agent-old"
	entry := expiryEntry(token, 10*time.Minute, time.Minute)
	var recorded struct {
		ExpiresAt time.Time `json:"expires_at"`
	}
	if err := json.Unmarshal([]byte(entry), &recorded); err != nil {
		t.Fatal(err)
	}
	for name, test := range map[string]struct {
		secrets memorySecretStore
		want    string
	}{
		"recorded expiry": {
			secrets: memorySecretStore{"test:agent-token": token, "test:agent-token-expiry": entry},
			want:    `{"expires_at":"` + recorded.ExpiresAt.UTC().Format(time.RFC3339) + `","token":"` + token + `"}`,
		},
		"no expiry":   {secrets: memorySecretStore{"test:agent-token": token}, want: `{"token":"` + token + `"}`},
		"virtual key": {secrets: memorySecretStore{"test:virtual-key": "sk-bf-test", "test:agent-token-expiry": entry}, want: `{"token":"sk-bf-test"}`},
	} {
		t.Run(name, func(t *testing.T) {
			runner, out, secretStore := newTestRunner(t, testRoundTripFunc(func(request *http.Request) (*http.Response, error) {
				return jsonResponse(request, `{"data":[]}`), nil
			}))
			maps.Copy(secretStore, test.secrets)
			if err := runner.Run(context.Background(), []string{"auth", "print-token", "--allow-virtual-key", "--format=json"}); err != nil {
				t.Fatal(err)
			}
			if got := out.String(); got != test.want+"\n" {
				t.Fatalf("stdout = %q, want %q", got, test.want)
			}
		})
	}
}

func TestPrintTokenJSONErrorsMatchText(t *testing.T) {
	var errs []string
	for _, format := range []string{"--format=text", "--format=json"} {
		runner, out, _ := newTestRunner(t, nil)
		err := runner.Run(context.Background(), []string{"auth", "print-token", "--allow-virtual-key", format})
		if err == nil || out.Len() != 0 {
			t.Fatalf("%s: err = %v, stdout = %q", format, err, out)
		}
		errs = append(errs, err.Error())
	}
	if errs[0] != errs[1] {
		t.Fatalf("errors differ: %q", errs)
	}
}
