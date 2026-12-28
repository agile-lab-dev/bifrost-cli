package app

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/maximhq/bifrost/cli/internal/config"
)

func TestCheckGateway(t *testing.T) {
	tests := []struct {
		name           string
		models         int
		refresh        int // when set, a session is stored and its refresh answers this
		url            string
		rejected, warn bool
	}{
		{name: "accepted", models: http.StatusOK},
		{name: "unauthorized", models: http.StatusUnauthorized, rejected: true},
		{name: "forbidden", models: http.StatusForbidden, rejected: true},
		{name: "expired session", models: http.StatusUnauthorized, refresh: http.StatusBadRequest, rejected: true},
		{name: "server error", models: http.StatusInternalServerError, warn: true},
		{name: "unsaved URL", models: http.StatusUnauthorized, refresh: http.StatusOK, url: "https://other.example", rejected: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			f := newRunFixture(t, Options{})
			f.app.statePath = f.statePath()
			if test.refresh != 0 {
				signedIn(t, f)
			}
			f.app.httpClient = &http.Client{Transport: testRoundTripper(func(request *http.Request) (*http.Response, error) {
				status, body := test.models, `{"data":[]}`
				switch request.URL.Path {
				case "/api/agent/auth/status":
					status, body = http.StatusOK, `{"idp_configured":true}`
				case "/api/agent/auth/refresh":
					status, body = test.refresh, `{}`
				}
				if test.url != "" && request.Header.Get("Authorization") != "" {
					t.Error("the session token was sent to an unsaved URL")
				}
				return &http.Response{
					StatusCode: status, Header: http.Header{"Content-Type": {"application/json"}},
					Body: io.NopCloser(strings.NewReader(body)), Request: request,
				}, nil
			})}
			url := testGateway
			if test.url != "" {
				url = test.url
			}

			l := &launcher{app: f.app, profile: &config.Profile{ID: "default", BaseURL: testGateway}}

			got := l.checkGateway(context.Background(), url, "")

			if got.Rejected != test.rejected || (got.Err != nil) != test.warn || !got.SSO {
				t.Fatalf("checkGateway() = %+v, want rejected %t, warning %t, SSO", got, test.rejected, test.warn)
			}
		})
	}
}
