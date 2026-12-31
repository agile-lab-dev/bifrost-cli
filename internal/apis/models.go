// Package apis joins gateway base URLs and parses /v1/models responses.
package apis

import (
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"sort"
	"strings"

	"github.com/bytedance/sonic"
)

// Model represents a single model entry returned by the /v1/models API.
type Model struct {
	ID string `json:"id"`
}

type listModelsResp struct {
	Data []Model `json:"data"`
}

// NormalizeBaseURL trims whitespace and trailing slashes from a base URL.
func NormalizeBaseURL(raw string) string {
	raw = strings.TrimSpace(raw)
	raw = strings.TrimSuffix(raw, "/")
	return raw
}

// BuildEndpoint joins a base URL with a path suffix, returning the full endpoint URL.
func BuildEndpoint(baseURL, suffix string) (string, error) {
	baseURL = NormalizeBaseURL(baseURL)
	u, err := url.Parse(baseURL)
	if err != nil || u.Scheme == "" || u.Host == "" {
		// The parse error is not wrapped: it repeats the raw URL, user:password included.
		return "", fmt.Errorf("invalid base url %q", baseURL[strings.LastIndex(baseURL, "@")+1:])
	}
	u.Path = strings.TrimSuffix(u.Path, "/") + suffix
	return u.String(), nil
}

// StripUserInfo removes user:password from a URL before it is printed. A value
// that does not parse as a URL with a host is cut after its last '@'.
func StripUserInfo(raw string) string {
	parsed, err := url.Parse(raw)
	if err == nil && parsed.Host != "" {
		if parsed.User == nil {
			return raw
		}
		parsed.User = nil
		return parsed.String()
	}
	at := strings.LastIndex(raw, "@")
	if at < 0 {
		return raw
	}
	start := 0
	if scheme := strings.Index(raw, "://"); scheme >= 0 && scheme < at {
		start = scheme + len("://")
	}
	return raw[:start] + raw[at+1:]
}

// ParseModels returns the sorted, de-duplicated model IDs from /v1/models.
func ParseModels(body []byte) ([]string, error) {
	var parsed listModelsResp
	if err := sonic.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("parse model response: %w", err)
	}

	set := map[string]struct{}{}
	for _, m := range parsed.Data {
		id := strings.TrimSpace(m.ID)
		if id == "" {
			continue
		}
		set[id] = struct{}{}
	}
	models := make([]string, 0, len(set))
	for m := range set {
		models = append(models, m)
	}
	sort.Strings(models)
	return models, nil
}

// ModelEntry is a /v1/models entry with the metadata that agent and editor configuration needs.
type ModelEntry struct {
	ID               string   `json:"id"`
	MaxInputTokens   int      `json:"max_input_tokens"`
	MaxOutputTokens  int      `json:"max_output_tokens"`
	SupportedMethods []string `json:"supported_methods"`
	// Pricing stays raw: Price skips a malformed one instead of failing the list.
	Pricing json.RawMessage `json:"pricing"`
	// Reasoning stays raw for the same reason: see Efforts.
	Reasoning json.RawMessage `json:"reasoning"`
}

// Efforts returns the reasoning effort levels the gateway reports for the model,
// or a default set when it reports none. It omits minimal, which the gateway accepts
// but which was not told apart from low (#32).
func (m ModelEntry) Efforts() []string {
	var reasoning struct {
		SupportedEfforts []string `json:"supported_efforts"`
	}
	if err := sonic.Unmarshal(m.Reasoning, &reasoning); err != nil || len(reasoning.SupportedEfforts) == 0 {
		return []string{"none", "low", "medium", "high", "xhigh", "max"}
	}
	return reasoning.SupportedEfforts
}

// SupportsChat reports whether the model answers chat requests. Most providers
// report no methods, so those models are assumed to chat.
func (m ModelEntry) SupportsChat() bool {
	return len(m.SupportedMethods) == 0 || slices.ContainsFunc(m.SupportedMethods, func(method string) bool {
		// Bifrost, Cohere and Gemini names for chat.
		return method == "chat_completion" || method == "chat" || method == "generateContent"
	})
}

// ParseModelEntries returns the /v1/models entries, sorted and de-duplicated by ID.
func ParseModelEntries(body []byte) ([]ModelEntry, error) {
	var parsed struct {
		Data []ModelEntry `json:"data"`
	}
	if err := sonic.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("parse model response: %w", err)
	}
	for i := range parsed.Data {
		parsed.Data[i].ID = strings.TrimSpace(parsed.Data[i].ID)
	}
	models := slices.DeleteFunc(parsed.Data, func(m ModelEntry) bool { return m.ID == "" })
	slices.SortStableFunc(models, func(a, b ModelEntry) int { return strings.Compare(a.ID, b.ID) })
	return slices.CompactFunc(models, func(a, b ModelEntry) bool { return a.ID == b.ID }), nil
}
