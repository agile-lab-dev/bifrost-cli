package apis

import (
	"strings"
	"testing"
)

// TestBuildEndpointErrorsDropUserInfo verifies an invalid base URL is reported
// without its user:password.
func TestBuildEndpointErrorsDropUserInfo(t *testing.T) {
	for _, baseURL := range []string{
		"canary:canary@gateway.example",
		"https://canary:canary pass@gateway.example",
		"https://canary:canary/pass@gateway.example",
	} {
		_, err := BuildEndpoint(baseURL, "/x")
		if err == nil || strings.Contains(err.Error(), "canary") || !strings.Contains(err.Error(), "gateway.example") {
			t.Errorf("BuildEndpoint(%q) error = %v, want it without user info", baseURL, err)
		}
	}
}

// TestParsePricesConvertsToPerMillion verifies per-token prices become USD per
// million tokens, keyed by model ID.
func TestParsePricesConvertsToPerMillion(t *testing.T) {
	prices, err := ParsePrices([]byte(`{"data":[{"id":" p/m ","pricing":{"prompt":"0.0000006","completion":"0.0000022","input_cache_read":"0.00000011","input_cache_write":"0.00000075"}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if want := (Price{Input: 0.6, Output: 2.2, CacheRead: 0.11, CacheWrite: 0.75}); prices["p/m"] != want {
		t.Errorf("price = %+v, want %+v", prices["p/m"], want)
	}
}

// TestParsePricesCacheReadFallsBackToInput covers a missing or unusable cache-read price.
func TestParsePricesCacheReadFallsBackToInput(t *testing.T) {
	for _, cacheRead := range []string{``, `,"input_cache_read":""`, `,"input_cache_read":"free"`, `,"input_cache_read":"-1"`} {
		prices, err := ParsePrices([]byte(`{"data":[{"id":"m","pricing":{"prompt":"0.000001","completion":"0.000002"` + cacheRead + `}}]}`))
		if err != nil {
			t.Fatal(err)
		}
		if got := prices["m"].CacheRead; got != 1 {
			t.Errorf("%q: cache read = %v, want the input price", cacheRead, got)
		}
	}
}

// TestParsePricesCacheWriteFallsBackToInput covers a missing or unusable
// cache-write price. The cache-read price is lower and would under-report.
func TestParsePricesCacheWriteFallsBackToInput(t *testing.T) {
	for _, cacheWrite := range []string{``, `,"input_cache_write":""`, `,"input_cache_write":"-1"`} {
		prices, err := ParsePrices([]byte(`{"data":[{"id":"m","pricing":{"prompt":"0.000001","completion":"0.000002","input_cache_read":"0.0000001"` + cacheWrite + `}}]}`))
		if err != nil {
			t.Fatal(err)
		}
		if got := prices["m"].CacheWrite; got != 1 {
			t.Errorf("%q: cache write = %v, want the input price", cacheWrite, got)
		}
	}
}

// TestParsePricesSkipsUnpricedModels verifies a model without a usable input and
// output price has none, and that a zero price is a price.
func TestParsePricesSkipsUnpricedModels(t *testing.T) {
	prices, err := ParsePrices([]byte(`{"data":[
		{"id":"none"},
		{"id":"half","pricing":{"prompt":"0.000001"}},
		{"id":"text","pricing":{"prompt":"cheap","completion":"0.000001"}},
		{"id":"negative","pricing":{"prompt":"-1","completion":"-1"}},
		{"id":"nan","pricing":{"prompt":"NaN","completion":"0.000001"}},
		{"id":"inf","pricing":{"prompt":"0.000001","completion":"Inf"}},
		{"id":"number","pricing":{"prompt":0.000001,"completion":0.000002}},
		{"id":"object","pricing":"n/a"},
		{"id":"free","pricing":{"prompt":"0","completion":"0"}}
	]}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(prices) != 1 {
		t.Errorf("priced models = %v, want only free", prices)
	}
	if price, ok := prices["free"]; !ok || price != (Price{}) {
		t.Errorf("free = %+v, %t", price, ok)
	}
}

// TestParsePricesRejectsMalformedBody verifies a broken response is an error.
func TestParsePricesRejectsMalformedBody(t *testing.T) {
	if _, err := ParsePrices([]byte(`{"data":`)); err == nil {
		t.Error("want an error")
	}
}
