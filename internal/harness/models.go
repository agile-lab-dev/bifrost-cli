package harness

import (
	"slices"
	"strings"
)

// Price is what the gateway charges for a model, in USD per million tokens.
type Price struct {
	Input, Output, CacheRead, CacheWrite float64
}

// Model is a gateway model as agent configuration needs it. A nil price and a
// zero limit are unknown.
type Model struct {
	ID                       string
	Price                    *Price
	ContextWindow, MaxOutput int
	Efforts                  []string // reasoning effort levels
}

// ModelLookup returns the gateway's chat models, and the selected model if the
// gateway lists it. It returns none when the list is unavailable.
type ModelLookup func(selected string) []Model

// piEntry is the model as a Pi provider lists it.
func (m Model) piEntry() map[string]any {
	// Pi turns thinking off for a model that does not declare reasoning.
	entry := map[string]any{"id": m.ID, "name": m.ID, "reasoning": true}
	if m.Price != nil {
		entry["cost"] = m.Price.piCost()
	}
	if m.ContextWindow > 0 {
		entry["contextWindow"] = m.ContextWindow
	}
	if m.MaxOutput > 0 {
		entry["maxTokens"] = m.MaxOutput
	}
	return entry
}

// piCost is the price as a Pi model entry holds it.
func (p Price) piCost() map[string]any {
	return map[string]any{"input": p.Input, "output": p.Output, "cacheRead": p.CacheRead, "cacheWrite": p.CacheWrite}
}

// opencodeCost is the price as an OpenCode model entry holds it.
func (p Price) opencodeCost() map[string]any {
	return map[string]any{"input": p.Input, "output": p.Output, "cache_read": p.CacheRead, "cache_write": p.CacheWrite}
}

// Find returns the models to set up, always including selected. listed reports
// whether they are the gateway's list.
func (lookup ModelLookup) Find(selected string) (models []Model, listed bool) {
	if lookup != nil {
		models = lookup(selected)
	}
	listed = len(models) > 0
	if !slices.ContainsFunc(models, func(m Model) bool { return m.ID == selected }) {
		models = append(models, Model{ID: selected})
		slices.SortFunc(models, func(a, b Model) int { return strings.Compare(a.ID, b.ID) })
	}
	return models, listed
}
