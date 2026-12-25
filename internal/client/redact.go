package client

import (
	"cmp"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
)

const redactedValue = "[redacted]"

// secretHeaders are the request headers whose values are redacted from a gateway error.
var secretHeaders = []string{"Authorization", "Proxy-Authorization", "x-bf-vk", "x-api-key", "x-goog-api-key", "api-key", "Cookie"}

// NewAPIError describes a non-successful response to req. It redacts from the
// response body the secrets req carried in its headers and URL, and the
// bodySecrets the CLI itself put in the request body.
func NewAPIError(req *http.Request, resp *http.Response, body []byte, bodySecrets ...string) *APIError {
	return &APIError{
		Method: req.Method, URL: StripUserInfo(req.URL.String()), StatusCode: resp.StatusCode, Header: resp.Header.Clone(),
		Body: redact(string(body), append(requestSecrets(req), bodySecrets...)),
	}
}

// requestSecrets returns the secrets carried by the headers and URL of req.
func requestSecrets(req *http.Request) []string {
	var found []string
	for _, name := range secretHeaders {
		for _, value := range req.Header.Values(name) {
			value = strings.TrimSpace(value)
			if strings.HasSuffix(name, "Authorization") {
				// Redact the credential and keep its scheme readable.
				if _, credential, ok := strings.Cut(value, " "); ok {
					value = strings.TrimSpace(credential)
				}
			}
			found = append(found, value)
		}
	}
	for _, cookie := range req.Cookies() {
		found = append(found, cookie.Value)
	}
	// net/http sends the URL's user info as a Basic credential on a copy of req.
	if user := req.URL.User; user != nil {
		password, _ := user.Password()
		found = append(found, base64.StdEncoding.EncodeToString([]byte(user.Username()+":"+password)))
	}
	return found
}

// redact replaces each secret in body, as sent and as a JSON string would
// spell it. Longer spellings go first, so none survives in part.
func redact(body string, values []string) string {
	var spellings []string
	for _, value := range values {
		if value != "" {
			spellings = append(spellings, value, jsonString(value, true), jsonString(value, false))
		}
	}
	slices.SortFunc(spellings, func(a, b string) int { return cmp.Compare(len(b), len(a)) })
	pairs := make([]string, 0, 2*len(spellings))
	for _, spelling := range spellings {
		pairs = append(pairs, spelling, redactedValue)
	}
	return strings.NewReplacer(pairs...).Replace(body)
}

// jsonString returns value as it reads between the quotes of a JSON string.
func jsonString(value string, escapeHTML bool) string {
	var encoded strings.Builder
	encoder := json.NewEncoder(&encoded)
	encoder.SetEscapeHTML(escapeHTML)
	_ = encoder.Encode(value) // encoding a string cannot fail
	return encoded.String()[1 : encoded.Len()-2]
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

// TransportError makes the error of a failed HTTP exchange safe to print. A
// refused redirect loses its *url.Error, which repeats the raw Location; any
// other *url.Error loses the user info of its URL.
func TransportError(err error) error {
	var urlErr *url.Error
	if !errors.As(err, &urlErr) {
		return err
	}
	if errors.Is(urlErr.Err, errRedirectRefused) {
		return urlErr.Err
	}
	urlErr.URL = StripUserInfo(urlErr.URL)
	return err
}
