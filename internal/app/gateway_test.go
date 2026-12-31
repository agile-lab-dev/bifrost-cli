package app

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/maximhq/bifrost/cli/internal/config"
	"github.com/maximhq/bifrost/cli/internal/ui/tui"
)

func TestCheckGateway(t *testing.T) {
	tests := []struct {
		name    string
		models  int
		refresh int // when set, a session is stored and its refresh answers this
		url     string
		want    tui.GatewayStatus
	}{
		{name: "accepted", models: http.StatusOK, want: tui.GatewayAccepted},
		{name: "unauthorized", models: http.StatusUnauthorized, want: tui.GatewayRejected},
		{name: "forbidden", models: http.StatusForbidden, want: tui.GatewayRejected},
		{name: "expired session", models: http.StatusUnauthorized, refresh: http.StatusBadRequest, want: tui.GatewayRejected},
		{name: "server error", models: http.StatusInternalServerError, want: tui.GatewayUnreachable},
		{name: "unsaved URL", models: http.StatusUnauthorized, refresh: http.StatusOK, url: "https://other.example", want: tui.GatewayRejected},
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

			got := l.checkGateway(context.Background(), url, "", config.Project{})

			if got.Status != test.want || (got.Err != nil) != (test.want == tui.GatewayUnreachable) || !got.SSO {
				t.Fatalf("checkGateway() = %+v, want status %d, SSO", got, test.want)
			}
		})
	}
}
