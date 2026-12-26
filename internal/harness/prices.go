package harness

// Price is what the gateway charges for a model, in USD per million tokens.
type Price struct {
	Input, Output, CacheRead, CacheWrite float64
}

// PriceLookup returns the price of a model, if known. Nil knows no price.
type PriceLookup func(model string) (Price, bool)

// piCost is the price as a Pi model entry holds it.
func (p Price) piCost() map[string]any {
	return map[string]any{"input": p.Input, "output": p.Output, "cacheRead": p.CacheRead, "cacheWrite": p.CacheWrite}
}

// opencodeCost is the price as an OpenCode model entry holds it.
func (p Price) opencodeCost() map[string]any {
	return map[string]any{"input": p.Input, "output": p.Output, "cache_read": p.CacheRead, "cache_write": p.CacheWrite}
}

func (lookup PriceLookup) find(model string) (Price, bool) {
	if lookup == nil {
		return Price{}, false
	}
	return lookup(model)
}
