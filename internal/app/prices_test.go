package app

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/maximhq/bifrost/cli/internal/harness"
	"github.com/maximhq/bifrost/cli/internal/runtime"
	"github.com/maximhq/bifrost/cli/internal/ui/tui"
)

const pricedModels = `{"data":[{"id":"p/m","pricing":{"prompt":"0.000001","completion":"0.000002"}},{"id":"p/free"}]}`

// TestPriceLookup fetches once, on first use, and warns about an unpriced model.
func TestPriceLookup(t *testing.T) {
	var warnings bytes.Buffer
	fetches := 0
	lookup := PriceLookup(func() ([]byte, error) {
		fetches++
		return []byte(pricedModels), nil
	}, &warnings)
	if fetches != 0 {
		t.Fatal("fetched before the first lookup")
	}
	want := harness.Price{Input: 1, Output: 2, CacheRead: 1, CacheWrite: 1}
	if got, ok := lookup("p/m"); !ok || got != want {
		t.Errorf("p/m = %+v, %t", got, ok)
	}
	if warnings.Len() != 0 {
		t.Errorf("warnings = %q", warnings.String())
	}
	if _, ok := lookup("p/free"); ok || !strings.Contains(warnings.String(), `no price for model "p/free"`) {
		t.Errorf("unpriced model: ok = %t, warnings = %q", ok, warnings.String())
	}
	if fetches != 1 {
		t.Errorf("fetches = %d", fetches)
	}
}

// TestPriceLookupWarnsWhenPricesCannotBeRead covers a failed fetch and a broken body.
func TestPriceLookupWarnsWhenPricesCannotBeRead(t *testing.T) {
	for name, fetch := range map[string]func() ([]byte, error){
		"fetch": func() ([]byte, error) { return nil, errors.New("gateway down") },
		"parse": func() ([]byte, error) { return []byte(`{`), nil },
	} {
		var warnings bytes.Buffer
		if _, ok := PriceLookup(fetch, &warnings)("p/m"); ok || !strings.Contains(warnings.String(), "warning: model prices unavailable") {
			t.Errorf("%s: ok = %t, warnings = %q", name, ok, warnings.String())
		}
	}
}

// TestRunLaunchSpecPricesModels verifies a launcher launch knows the gateway's prices.
func TestRunLaunchSpecPricesModels(t *testing.T) {
	f := newRunFixture(t, Options{})
	f.writeConfig(`{"base_url":"https://gw.example"}`)
	f.app.httpClient = &http.Client{Transport: testRoundTripper(func(request *http.Request) (*http.Response, error) {
		response, err := f.roundTrip(request)
		if err == nil && request.URL.Path == "/v1/models" {
			response.Body = io.NopCloser(strings.NewReader(pricedModels))
		}
		return response, err
	})}
	f.choosers = []chooserStep{pick(tui.ChooserResult{Harness: "pi", Model: "p/m", VirtualKey: "sk-bf-vk"})}

	f.run()

	if got, ok := f.specs[0].Prices("p/m"); !ok || got.Output != 2 {
		t.Errorf("price = %+v, %t; stderr %q", got, ok, f.errOut.String())
	}
}

// TestRunTabbedReportsPriceWarningsAsNotices keeps warnings visible in tab mode,
// where the next frame paints over stderr.
func TestRunTabbedReportsPriceWarningsAsNotices(t *testing.T) {
	f := newRunFixture(t, Options{Tabs: true})
	f.writeConfig(`{"base_url":"https://gw.example"}`)
	f.choosers = []chooserStep{pick(tui.ChooserResult{Harness: "pi", Model: "p/m", VirtualKey: "sk-bf-vk"})}
	var notices []string
	f.app.runTabbed = func(ctx context.Context, _, _ io.Writer, _, _ string, newTab runtime.NewTabFunc) error {
		spec, err := newTab(ctx, func(_ runtime.TabNoticeLevel, message string) { notices = append(notices, message) }, nil, nil, nil)
		if err != nil {
			return err
		}
		spec.Prices("p/m")
		return runtime.ErrQuit
	}

	f.run()

	if len(notices) != 1 || !strings.Contains(notices[0], `no price for model "p/m"`) || strings.Contains(f.errOut.String(), "price") {
		t.Errorf("notices = %q, stderr = %q", notices, f.errOut.String())
	}
}
