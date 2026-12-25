package client

import (
	"cmp"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"testing"
)

// FuzzBuildEndpoint checks that an endpoint stays at the base URL's scheme, host
// and user info, below its path, with no "." or ".." segment there.
func FuzzBuildEndpoint(f *testing.F) {
	for _, base := range []string{
		"https://gateway.example", "https://user:p%40ss@gw.example:8443/base/", "http://localhost:8080/a%2Fb",
		"http://[::1]:8080", "https://gateway.example/v1/..",
	} {
		for _, path := range []string{
			"", "/v1/models?x=1#y", "api/openai%2Fgpt-4", "/api/%252e%252e", "/api/..%2f", "//other/x",
			"https://other/x", "///other", "?q=/../", "@other", "58:2::255:0:0",
		} {
			f.Add(base, path)
		}
	}
	f.Fuzz(func(t *testing.T, baseURL, path string) {
		endpoint, err := BuildEndpoint(baseURL, path, nil)
		if err != nil {
			return
		}
		base, err := url.Parse(strings.TrimSpace(baseURL))
		if err != nil {
			t.Fatalf("BuildEndpoint accepted the base %q: %v", baseURL, err)
		}
		got, err := url.Parse(endpoint)
		if err != nil {
			t.Fatalf("BuildEndpoint(%q, %q) = %q: %v", baseURL, path, endpoint, err)
		}
		if got.Scheme != base.Scheme || got.Host != base.Host ||
			(got.User == nil) != (base.User == nil) || got.User.String() != base.User.String() {
			t.Errorf("BuildEndpoint(%q, %q) = %q leaves the base", baseURL, path, endpoint)
		}
		rest, ok := strings.CutPrefix(got.Path, strings.TrimSuffix(base.Path, "/")+"/")
		if !ok {
			t.Errorf("BuildEndpoint(%q, %q) = %q is not below the base path", baseURL, path, endpoint)
		}
		for segment := range strings.SplitSeq(rest, "/") {
			if segment == "." || segment == ".." {
				t.Errorf("BuildEndpoint(%q, %q) = %q holds a %q segment", baseURL, path, endpoint, segment)
			}
		}
	})
}

// FuzzRejectInsecureRedirect checks that a followed redirect keeps the host and
// the effective port, and leaves HTTPS only for a loopback host.
func FuzzRejectInsecureRedirect(f *testing.F) {
	urls := []string{
		"https://gw/a", "https://gw:443/b", "https://gw:8443/b", "http://gw/a", "https://GW./a",
		"http://localhost:8080/a", "https://localhost:8080/a", "http://127.0.0.1/a", "https://[::1]/a",
		"https://user:pw@other/b?token=x", "ftp://gw:443/a",
	}
	for _, from := range urls {
		for _, to := range urls {
			f.Add(from, to)
		}
	}
	defaultPorts := map[string]string{"http": "80", "https": "443"}
	f.Fuzz(func(t *testing.T, from, to string) {
		previous, err := http.NewRequest(http.MethodGet, from, nil)
		if err != nil {
			return
		}
		next, err := http.NewRequest(http.MethodGet, to, nil)
		if err != nil {
			return
		}
		if rejectInsecureRedirect(next, []*http.Request{previous}) != nil {
			return
		}
		old, target := previous.URL, next.URL
		if !strings.EqualFold(old.Hostname(), target.Hostname()) {
			t.Errorf("%q to %q: another host is followed", from, to)
		}
		ip, _ := netip.ParseAddr(target.Hostname())
		loopback := ip.IsLoopback() || strings.EqualFold(target.Hostname(), "localhost")
		if old.Scheme == "https" && target.Scheme != "https" && !loopback {
			t.Errorf("%q to %q: HTTPS is left", from, to)
		}
		// net/http follows no other scheme, so only these have a port to keep.
		if defaultPorts[old.Scheme] != "" && defaultPorts[target.Scheme] != "" &&
			cmp.Or(old.Port(), defaultPorts[old.Scheme]) != cmp.Or(target.Port(), defaultPorts[target.Scheme]) {
			t.Errorf("%q to %q: another port is followed", from, to)
		}
	})
}
