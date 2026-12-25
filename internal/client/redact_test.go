package client

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

// echoFailure answers 500 with the request's headers and body: the body as
// sent, decoded, and re-encoded without HTML escaping.
func echoFailure(request *http.Request) (*http.Response, error) {
	var sent []byte
	if request.Body != nil {
		sent, _ = io.ReadAll(request.Body)
	}
	var decoded map[string]string
	_ = json.Unmarshal(sent, &decoded)
	var echo strings.Builder
	encoder := json.NewEncoder(&echo)
	encoder.SetEscapeHTML(false)
	for _, value := range []any{request.Header, decoded} {
		if err := encoder.Encode(value); err != nil {
			return nil, err
		}
	}
	echo.Write(sent)
	for _, value := range decoded {
		echo.WriteString("\n" + value)
	}
	return &http.Response{
		StatusCode: http.StatusInternalServerError, Header: http.Header{},
		Body: io.NopCloser(strings.NewReader(echo.String())), Request: request,
	}, nil
}

// TestClientErrorRedactsSentSecrets verifies that no key, token, cookie, body
// secret or base-URL credential comes back in a buffered or streaming error.
func TestClientErrorRedactsSentSecrets(t *testing.T) {
	password := `pa&<"canary-password`
	body, err := json.Marshal(map[string]string{"password": password})
	if err != nil {
		t.Fatal(err)
	}
	headers := http.Header{}
	headers.Set("Proxy-Authorization", "Basic canary-proxy")
	headers.Set("x-api-key", "canary-x-api")
	headers.Set("x-goog-api-key", "canary-goog")
	headers.Set("api-key", "canary-azure")
	headers.Set("Cookie", "token=canary-cookie; other=canary-second-cookie")
	// net/http turns the URL's user info into this value when no Authorization is set.
	basic := base64.StdEncoding.EncodeToString([]byte("canary-user:canary-pass"))

	for name, mode := range map[string]AuthMode{"management": AuthManagement, "virtual key": AuthInference} {
		api := New("https://canary-user:canary-pass@gateway.example",
			Credentials{ManagementKey: "canary-management", VirtualKey: "canary-virtual-key"}, time.Second)
		api.HTTPClient = &http.Client{Transport: roundTripFunc(echoFailure)}
		request := Request{
			Method: http.MethodPost, Path: "/x", Headers: headers, Body: body, Auth: mode,
			BodySecrets: []string{password},
		}
		_, doErr := api.Do(context.Background(), request)
		streamErr := api.Stream(context.Background(), request, io.Discard)
		for path, got := range map[string]error{"buffered": doErr, "stream": streamErr} {
			var apiErr *APIError
			if !errors.As(got, &apiErr) {
				t.Fatalf("%s %s: error = %v, want *APIError", name, path, got)
			}
			for _, text := range []string{apiErr.Body, got.Error()} {
				if strings.Contains(text, "canary") || strings.Contains(text, basic) || !strings.Contains(text, "[redacted]") {
					t.Errorf("%s %s: secrets not redacted: %s", name, path, text)
				}
			}
		}
	}
}

// TestClientErrorRedactsBeforeTruncating verifies a secret that straddles the
// display limit leaves no prefix behind, and empty secrets change nothing.
func TestClientErrorRedactsBeforeTruncating(t *testing.T) {
	body := strings.Repeat("x", maxErrorDisplayBytes-6) + "canary-secret"
	api := New("https://gateway.example", Credentials{}, time.Second)
	api.HTTPClient = &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusBadGateway, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: request}, nil
	})}
	_, err := api.Do(context.Background(), Request{
		Path: "/x", Headers: http.Header{"X-Api-Key": {""}}, BodySecrets: []string{"", "canary-secret"},
	})
	if err == nil || strings.Contains(err.Error(), "canary") {
		t.Fatalf("truncated error kept part of the secret: %v", err)
	}
	if want := strings.Repeat("x", maxErrorDisplayBytes-6) + "[redac"; !strings.Contains(err.Error(), want) {
		t.Fatalf("error = %v, want the body redacted and otherwise unchanged", err)
	}
}

// TestClientErrorRedactsPartialEchoes verifies a gateway that echoes only part
// of what was sent, such as a token without its scheme, gets it redacted too.
func TestClientErrorRedactsPartialEchoes(t *testing.T) {
	for _, test := range []struct {
		headers     http.Header
		bodySecrets []string
		echo, want  string
	}{
		{headers: http.Header{"Authorization": {"Bearer canary-token"}}, echo: "bad key canary-token", want: "bad key [redacted]"},
		{headers: http.Header{"Proxy-Authorization": {"Basic canary-proxy"}}, echo: "bad key canary-proxy", want: "bad key [redacted]"},
		{headers: http.Header{"Cookie": {"a=canary-first; b=canary-second"}}, echo: "no session canary-second", want: "no session [redacted]"},
		// A cookie without "=" has no value of its own: only the whole header matches.
		{headers: http.Header{"Cookie": {"canary-nameless"}}, echo: "bad cookie canary-nameless", want: "bad cookie [redacted]"},
		// The shorter secret must not cut the longer one in two.
		{bodySecrets: []string{"canary", "canary-tail"}, echo: "rejected canary-tail", want: "rejected [redacted]"},
	} {
		api := New("https://gateway.example", Credentials{}, time.Second)
		api.HTTPClient = &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusUnauthorized, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(test.echo)), Request: request}, nil
		})}
		_, err := api.Do(context.Background(), Request{Path: "/x", Auth: AuthNone, Headers: test.headers, BodySecrets: test.bodySecrets})
		var apiErr *APIError
		if !errors.As(err, &apiErr) || apiErr.Body != test.want {
			t.Errorf("echo %q: error = %v, want body %q", test.echo, err, test.want)
		}
	}
}

// TestPrintedURLsDropUserInfo verifies the --debug line, the request URL in
// gateway and transport errors, and endpoint errors carry no user info.
func TestPrintedURLsDropUserInfo(t *testing.T) {
	for name, transport := range map[string]roundTripFunc{
		"gateway error": echoFailure,
		"transport error": func(*http.Request) (*http.Response, error) {
			return nil, errors.New("connection reset")
		},
	} {
		api := New("https://canary-token@gateway.example", Credentials{}, time.Second)
		api.HTTPClient = &http.Client{Transport: transport}
		var debug bytes.Buffer
		api.DebugWriter = &debug
		_, doErr := api.Do(context.Background(), Request{Path: "/x", Auth: AuthNone})
		streamErr := api.Stream(context.Background(), Request{Path: "/x", Auth: AuthNone}, io.Discard)
		for path, got := range map[string]error{"buffered": doErr, "stream": streamErr} {
			if got == nil || strings.Contains(got.Error(), "canary") || !strings.Contains(got.Error(), "https://gateway.example/x") {
				t.Errorf("%s %s: error = %v", name, path, got)
			}
		}
		if strings.Contains(debug.String(), "canary") || !strings.Contains(debug.String(), "> GET https://gateway.example/x") {
			t.Errorf("%s: debug output = %q", name, debug.String())
		}
	}
	for _, baseURL := range []string{
		"http://canary:canary@gateway.example",
		"canary:canary@gateway.example",
		"https://canary:canary pass@gateway.example",
		"https://canary:canary/pass@gateway.example",
	} {
		_, err := BuildEndpoint(baseURL, "/x", nil)
		if err == nil || strings.Contains(err.Error(), "canary") || !strings.Contains(err.Error(), "gateway.example") {
			t.Errorf("BuildEndpoint(%q) error = %v", baseURL, err)
		}
	}
}
