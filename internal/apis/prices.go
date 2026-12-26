package apis

import (
	"math"
	"strconv"

	"github.com/bytedance/sonic"
)

// Price is what the gateway charges for a model, in USD per million tokens.
type Price struct {
	Input, Output, CacheRead, CacheWrite float64
}

// ParsePrices returns the prices in a /v1/models response by model ID, leaving
// out the models without one.
func ParsePrices(body []byte) (map[string]Price, error) {
	models, err := ParseModelEntries(body)
	if err != nil {
		return nil, err
	}
	prices := map[string]Price{}
	for _, model := range models {
		if price, ok := model.Price(); ok {
			prices[model.ID] = price
		}
	}
	return prices, nil
}

// Price returns the model's price, if it has a usable input and output price. A
// missing cache-read or cache-write price is the input price, which errs towards
// over-reporting.
func (m ModelEntry) Price() (Price, bool) {
	// The gateway sends USD per token as strings.
	var pricing struct {
		Prompt          string `json:"prompt"`
		Completion      string `json:"completion"`
		InputCacheRead  string `json:"input_cache_read"`
		InputCacheWrite string `json:"input_cache_write"`
	}
	if sonic.Unmarshal(m.Pricing, &pricing) != nil {
		return Price{}, false
	}
	input, inputOK := perMillion(pricing.Prompt)
	output, outputOK := perMillion(pricing.Completion)
	if !inputOK || !outputOK {
		return Price{}, false
	}
	cacheRead, ok := perMillion(pricing.InputCacheRead)
	if !ok {
		cacheRead = input
	}
	cacheWrite, ok := perMillion(pricing.InputCacheWrite)
	if !ok {
		cacheWrite = input
	}
	return Price{Input: input, Output: output, CacheRead: cacheRead, CacheWrite: cacheWrite}, true
}

// perMillion converts a price per token to one per million tokens.
func perMillion(perToken string) (float64, bool) {
	value, err := strconv.ParseFloat(perToken, 64)
	if err != nil || value < 0 || math.IsNaN(value) || math.IsInf(value*1e15, 0) {
		return 0, false
	}
	// Rounding drops the binary noise of the multiplication (0.29999999999999999).
	return math.Round(value*1e15) / 1e9, true
}
