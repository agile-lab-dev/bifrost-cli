package app

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/maximhq/bifrost/cli/internal/harness"
	"github.com/maximhq/bifrost/cli/internal/runtime"
	"github.com/maximhq/bifrost/cli/internal/ui/tui"
)

const pricedModels = `{"data":[{"id":"p/m","pricing":{"prompt":"0.000001","completion":"0.000002"}},{"id":"p/free","max_input_tokens":9,"max_output_tokens":3},{"id":"p/embed","supported_methods":["embedding"]}]}`

// priced returns the price of id in models.
func priced(models []harness.Model, id string) *harness.Price {
	for _, model := range models {
		if model.ID == id {
			return model.Price
		}
	}
	return nil
}

// TestModelLookup fetches once, on first use, lists chat models and warns only
// about an unpriced selected model.
func TestModelLookup(t *testing.T) {
	var warnings bytes.Buffer
	fetches := 0
	lookup := ModelLookup(func() ([]byte, error) {
		fetches++
		return []byte(pricedModels), nil
	}, &warnings)
	if fetches != 0 {
		t.Fatal("fetched before the first lookup")
	}
	want := []harness.Model{
		{ID: "p/free", ContextWindow: 9, MaxOutput: 3},
		{ID: "p/m", Price: &harness.Price{Input: 1, Output: 2, CacheRead: 1, CacheWrite: 1}},
	}
	if got := lookup("p/m"); !reflect.DeepEqual(got, want) || warnings.Len() != 0 {
		t.Errorf("models = %+v, warnings = %q", got, warnings.String())
	}
	if got := lookup("p/free"); len(got) != 2 || !strings.Contains(warnings.String(), `no price for model "p/free"`) {
		t.Errorf("unpriced model: models = %+v, warnings = %q", got, warnings.String())
	}
	// A selected non-chat model is listed too.
	if got := lookup("p/embed"); len(got) != 3 {
		t.Errorf("selected non-chat model: models = %+v", got)
	}
	if fetches != 1 {
		t.Errorf("fetches = %d", fetches)
	}
}

// TestModelLookupWarnsWithoutList covers a failed fetch, a broken body and a
// gateway with no chat model.
func TestModelLookupWarnsWithoutList(t *testing.T) {
	for name, fetch := range map[string]func() ([]byte, error){
		"fetch": func() ([]byte, error) { return nil, errors.New("gateway down") },
		"parse": func() ([]byte, error) { return []byte(`{`), nil },
		"empty": func() ([]byte, error) { return []byte(`{"data":[]}`), nil },
	} {
		var warnings bytes.Buffer
		if got := ModelLookup(fetch, &warnings)("p/m"); len(got) != 0 || !strings.Contains(warnings.String(), `warning: gateway models unavailable, configured models are kept and "p/m" is added if missing: `) {
			t.Errorf("%s: models = %+v, warnings = %q", name, got, warnings.String())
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

	if got := priced(f.specs[0].Models("p/m"), "p/m"); got == nil || got.Output != 2 {
		t.Errorf("price = %+v; stderr %q", got, f.errOut.String())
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
		spec.Models("p/m")
		return runtime.ErrQuit
	}

	f.run()

	if len(notices) != 1 || !strings.Contains(notices[0], `no price for model "p/m"`) || strings.Contains(f.errOut.String(), "price") {
		t.Errorf("notices = %q, stderr = %q", notices, f.errOut.String())
	}
}
