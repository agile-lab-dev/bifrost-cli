package client

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// TestRedirectPolicyComparesEffectivePort verifies a redirect keeps its host and
// effective port, and that a refused target is named by scheme, host and path.
func TestRedirectPolicyComparesEffectivePort(t *testing.T) {
	for _, test := range []struct{ from, to, refusal string }{
		{from: "https://gw/a", to: "https://gw:443/b"},
		{from: "https://gw:443/a", to: "https://gw/b"},
		{from: "http://localhost:80/a", to: "http://localhost/b"},
		{from: "https://localhost:8080/a", to: "http://localhost:8080/b"},
		{from: "http://localhost:8080/a", to: "https://localhost:8080/b"},
		{from: "https://gw/a", to: "https://gw:8443/b", refusal: "different host or port: https://gw:8443/b"},
		{from: "https://gw:8443/a", to: "https://gw/b", refusal: "different host or port: https://gw/b"},
		{from: "https://localhost/a", to: "http://localhost/b", refusal: "different host or port: http://localhost/b"},
		{from: "http://localhost/a", to: "https://localhost/b", refusal: "different host or port: https://localhost/b"},
		{from: "https://gw:8443/a", to: "http://gw:8443/b?k=canary", refusal: "HTTPS to http redirect to http://gw:8443/b"},
		{from: "https://gw/a", to: "https://canary:canary@other/b%2Fc?token=canary#canary", refusal: "different host or port: https://other/b%2Fc"},
	} {
		previous, err := http.NewRequest(http.MethodGet, test.from, nil)
		if err != nil {
			t.Fatal(err)
		}
		next, err := http.NewRequest(http.MethodGet, test.to, nil)
		if err != nil {
			t.Fatal(err)
		}
		err = rejectInsecureRedirect(next, []*http.Request{previous})
		switch {
		case test.refusal == "" && err != nil:
			t.Errorf("%s to %s: error = %v, want followed", test.from, test.to, err)
		case test.refusal != "" && (err == nil || !strings.HasSuffix(err.Error(), test.refusal)):
			t.Errorf("%s to %s: error = %v, want suffix %q", test.from, test.to, err, test.refusal)
		}
	}
}

// TestClientRejectsRedirectToAnotherPort verifies nothing reaches another port
// on the same host, and the error repeats neither user info nor query.
func TestClientRejectsRedirectToAnotherPort(t *testing.T) {
	var reached atomic.Bool
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached.Store(true) }))
	defer target.Close()
	location := strings.Replace(target.URL, "://", "://canary:canary@", 1) + "/stolen?token=canary"
	gateway := httptest.NewServer(http.RedirectHandler(location, http.StatusTemporaryRedirect))
	defer gateway.Close()

	api := New(gateway.URL, Credentials{VirtualKey: "sk-bf-test"}, time.Second)
	_, doErr := api.Do(context.Background(), Request{Path: "/x"})
	streamErr := api.Stream(context.Background(), Request{Path: "/x"}, io.Discard)
	want := "request gateway: refusing to follow redirect to a different host or port: " + target.URL + "/stolen"
	for path, err := range map[string]error{"buffered": doErr, "stream": streamErr} {
		if err == nil || err.Error() != want {
			t.Errorf("%s: error = %v, want %q", path, err, want)
		}
	}
	if reached.Load() {
		t.Fatal("redirect target received a request")
	}
}

// TestClientStopsRedirectLoop verifies a gateway that redirects to itself gets
// the standard ten requests, not one per round trip until a timeout.
func TestClientStopsRedirectLoop(t *testing.T) {
	var requests atomic.Int64
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		http.Redirect(w, r, r.URL.Path, http.StatusTemporaryRedirect)
	}))
	defer gateway.Close()

	api := New(gateway.URL, Credentials{}, time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	want := "request gateway: refusing to follow redirect after 10 requests"
	for path, do := range map[string]func() error{
		"buffered": func() error { _, err := api.Do(ctx, Request{Path: "/x"}); return err },
		"stream":   func() error { return api.Stream(ctx, Request{Path: "/x"}, io.Discard) },
	} {
		requests.Store(0)
		if err := do(); err == nil || err.Error() != want {
			t.Errorf("%s: error = %v, want %q", path, err, want)
		}
		if got := requests.Load(); got != 10 {
			t.Errorf("%s: requests = %d, want 10", path, got)
		}
	}
}
