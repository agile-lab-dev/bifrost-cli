package app

import (
	"fmt"
	"io"
	"sync"

	"github.com/maximhq/bifrost/cli/internal/apis"
	"github.com/maximhq/bifrost/cli/internal/harness"
	"github.com/maximhq/bifrost/cli/internal/runtime"
)

// PriceLookup prices models from the /v1/models response that fetch returns, so
// that an agent's cost stats match the gateway. It fetches on the first lookup
// only, so agents that record no costs cause no request, and warns on warn
// about a model it cannot price.
func PriceLookup(fetch func() ([]byte, error), warn io.Writer) harness.PriceLookup {
	load := sync.OnceValues(func() (map[string]apis.Price, error) {
		body, err := fetch()
		if err != nil {
			return nil, err
		}
		return apis.ParsePrices(body)
	})
	return func(model string) (harness.Price, bool) {
		prices, err := load()
		if err != nil {
			_, _ = fmt.Fprintf(warn, "warning: model prices unavailable, cost stats will not match the gateway: %v\n", err)
			return harness.Price{}, false
		}
		price, ok := prices[model]
		if !ok {
			_, _ = fmt.Fprintf(warn, "warning: the gateway has no price for model %q, cost stats will not match\n", model)
		}
		return harness.Price(price), ok
	}
}

// noticeWriter shows each write as a tab notice.
type noticeWriter func(runtime.TabNoticeLevel, string)

// Write implements io.Writer.
func (notify noticeWriter) Write(message []byte) (int, error) {
	notify(runtime.TabNoticeInfo, string(message))
	return len(message), nil
}
