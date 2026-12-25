package command

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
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
