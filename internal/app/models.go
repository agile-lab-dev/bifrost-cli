package app

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"sync"

	"github.com/maximhq/bifrost/cli/internal/apis"
	"github.com/maximhq/bifrost/cli/internal/harness"
	"github.com/maximhq/bifrost/cli/internal/runtime"
)

// ModelLookup lists the gateway's chat models from the /v1/models response that
// fetch returns, with their prices and token limits. It fetches on the first
// lookup only, so agents that need no list cause no request, and warns on warn
// when it has no list or no price for the selected model.
func ModelLookup(fetch func() ([]byte, error), warn io.Writer) harness.ModelLookup {
	load := sync.OnceValues(func() ([]apis.ModelEntry, error) {
		body, err := fetch()
		if err != nil {
			return nil, err
		}
		entries, err := apis.ParseModelEntries(body)
		if err == nil && !slices.ContainsFunc(entries, apis.ModelEntry.SupportsChat) {
			err = errors.New("the gateway lists no chat models")
		}
		return entries, err
	})
	return func(selected string) []harness.Model {
		entries, err := load()
		if err != nil {
			_, _ = fmt.Fprintf(warn, "warning: gateway models unavailable, configured models are kept and %q is added if missing: %v\n", selected, err)
			return nil
		}
		var models []harness.Model
		priced := false
		for _, entry := range entries {
			if !entry.SupportsChat() && entry.ID != selected {
				continue
			}
			model := harness.Model{ID: entry.ID, ContextWindow: entry.MaxInputTokens, MaxOutput: entry.MaxOutputTokens}
			if price, ok := entry.Price(); ok {
				converted := harness.Price(price)
				model.Price = &converted
				priced = priced || entry.ID == selected
			}
			models = append(models, model)
		}
		if !priced {
			_, _ = fmt.Fprintf(warn, "warning: the gateway has no price for model %q, cost stats will not match\n", selected)
		}
		return models
	}
}

// noticeWriter shows each write as a tab notice.
type noticeWriter func(runtime.TabNoticeLevel, string)

// Write implements io.Writer.
func (notify noticeWriter) Write(message []byte) (int, error) {
	notify(runtime.TabNoticeInfo, string(message))
	return len(message), nil
}
