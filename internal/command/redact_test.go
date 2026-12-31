package command

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/maximhq/bifrost/cli/internal/config"
)

// TestCommandErrorsRedactSentSecrets verifies the secrets a command sends never
// come back when the gateway echoes them.
func TestCommandErrorsRedactSentSecrets(t *testing.T) {
	secret := `pa&<"canary-secret`
	for name, args := range map[string][]string{
		"password login":      {"auth", "login", "--username", "admin", "--password-stdin"},
		"provider credential": {"credentials", "create", "openai", "--name", "primary", "--value-stdin"},
		"request header":      {"request", "GET", "/api/x", "--header", "x-api-key: canary-header"},
	} {
		t.Run(name, func(t *testing.T) {
			runner, _, _ := newTestRunner(t, testRoundTripFunc(func(request *http.Request) (*http.Response, error) {
				echo := request.Header.Get("x-api-key")
				if request.Body != nil {
					body, err := io.ReadAll(request.Body)
					if err != nil {
						return nil, err
					}
					echo += string(body)
				}
				response := jsonResponse(request, echo)
				response.StatusCode = http.StatusInternalServerError
				return response, nil
			}))
			runner.In = strings.NewReader(secret + "\n")
			err := runner.Run(context.Background(), args)
			if err == nil || strings.Contains(err.Error(), "canary") || !strings.Contains(err.Error(), "[redacted]") {
				t.Fatalf("error = %v, want the secret redacted", err)
			}
		})
	}
}

// TestDebugAndDryRunDropUserInfo verifies printed request URLs carry no user info.
func TestDebugAndDryRunDropUserInfo(t *testing.T) {
	for _, args := range [][]string{
		{"providers", "list", "--dry-run", "--output", "json"},
		{"request", "GET", "/api/x", "--debug"},
	} {
		runner, out, _ := newTestRunner(t, testRoundTripFunc(func(request *http.Request) (*http.Response, error) {
			return jsonResponse(request, `{}`), nil
		}))
		var errOut bytes.Buffer
		runner.ErrOut = &errOut
		args = append([]string{"--base-url", "https://canary:canary@gateway.example"}, args...)
		if err := runner.Run(context.Background(), args); err != nil {
			t.Fatal(err)
		}
		printed := out.String() + errOut.String()
		if strings.Contains(printed, "canary") || !strings.Contains(printed, "https://gateway.example/api/") {
			t.Fatalf("%v printed %q", args, printed)
		}
	}
}

// TestConfiguredGatewayIsPrintedWithoutUserInfo verifies the commands that
// display the context's gateway leave out the user:password of its URL.
func TestConfiguredGatewayIsPrintedWithoutUserInfo(t *testing.T) {
	for _, command := range []string{
		"status --output json",
		"context list --output json",
		"context show --output json",
		"config get --output json",
		"config get base-url",
		"auth login --username admin --password-stdin",
		"auth login",
	} {
		t.Run(command, func(t *testing.T) {
			runner, out, _ := newTestRunner(t, testRoundTripFunc(func(request *http.Request) (*http.Response, error) {
				return jsonResponse(request, `{"idp_configured":true,"token":"session","agent_access_token":"ck-bf-agent-login","refresh_token":"refresh"}`), nil
			}))
			state, err := config.LoadState(runner.StatePath)
			if err != nil {
				t.Fatal(err)
			}
			state.Profiles[0].BaseURL = "https://canary:canary@gateway.example"
			if err := config.SaveState(runner.StatePath, state); err != nil {
				t.Fatal(err)
			}
			var errOut bytes.Buffer
			runner.ErrOut = &errOut
			runner.In = strings.NewReader("password\n")
			runner.OpenBrowser = func(target string) error {
				if !strings.HasPrefix(target, "https://canary:canary@gateway.example/") {
					t.Errorf("browser opened %q, want the URL as configured", target)
				}
				return completeSignIn(t, target)
			}

			if err := runner.Run(context.Background(), strings.Fields(command)); err != nil {
				t.Fatal(err)
			}

			printed := out.String() + errOut.String()
			if strings.Contains(printed, "canary") || !strings.Contains(out.String(), "https://gateway.example") {
				t.Fatalf("printed %q", printed)
			}
		})
	}
}

// completeSignIn answers the sign-in URL as the gateway does after a login.
func completeSignIn(t *testing.T, target string) error {
	t.Helper()
	authorization, err := url.Parse(target)
	if err != nil {
		return err
	}
	callback := authorization.Query().Get("redirect_uri") + "?" + url.Values{
		"state": {authorization.Query().Get("state")}, "code": {"test-code"},
	}.Encode()
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, callback, nil)
	if err != nil {
		return err
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return err
	}
	return response.Body.Close()
}

// TestRefusedRedirectExitsWithGeneralError pins the exit code of a redirect the
// client will not follow.
func TestRefusedRedirectExitsWithGeneralError(t *testing.T) {
	gateway := httptest.NewServer(http.RedirectHandler("https://canary:canary@other.example/x?token=canary", http.StatusTemporaryRedirect))
	defer gateway.Close()
	runner, _, _ := newTestRunner(t, nil)
	runner.HTTPClient = nil // keep the client's own redirect policy
	err := runner.Run(context.Background(), []string{"--base-url", gateway.URL, "request", "GET", "/api/x"})
	if err == nil || ExitCode(err) != ExitGeneral || strings.Contains(err.Error(), "canary") ||
		!strings.Contains(err.Error(), "different host or port") {
		t.Fatalf("exit code %d, error = %v", ExitCode(err), err)
	}
}
