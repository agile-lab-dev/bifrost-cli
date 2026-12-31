package sessionauth

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"time"

	"github.com/maximhq/bifrost/cli/internal/secrets"
)

const (
	// expiryMargin is how long before expiry a token is refreshed.
	expiryMargin = 2 * time.Minute
	// recheckAfter bounds how long a revoked token is still considered usable.
	recheckAfter = 5 * time.Minute
)

// TokenState says what an access token needs before it is used.
type TokenState int

const (
	// TokenUnvalidated has no recent gateway check, so it must be validated.
	TokenUnvalidated TokenState = iota
	// TokenFresh can be used without a gateway request.
	TokenFresh
	// TokenExpiring should be refreshed.
	TokenExpiring
)

// tokenExpiry is the keyring entry. The hash ties it to one token, so a token
// written by an older CLI or given by the environment never inherits it.
type tokenExpiry struct {
	TokenSHA256 string    `json:"token_sha256"`
	ExpiresAt   time.Time `json:"expires_at"`
	CheckedAt   time.Time `json:"checked_at"`
}

// CheckToken reports the state of token according to the recorded expiry.
func CheckToken(store Store, profileID, token string) TokenState {
	entry, ok := readExpiry(store, profileID, token)
	switch {
	case ok && time.Until(entry.ExpiresAt) <= expiryMargin:
		return TokenExpiring
	case !ok || time.Since(entry.CheckedAt) >= recheckAfter:
		return TokenUnvalidated
	default:
		return TokenFresh
	}
}

// Expiry returns the recorded expiry of token, if any.
func Expiry(store Store, profileID, token string) (time.Time, bool) {
	entry, ok := readExpiry(store, profileID, token)
	return entry.ExpiresAt, ok
}

// RecordExpiry stores the lifetime of a token the gateway has just issued.
func RecordExpiry(store Store, profileID, token string, expiresIn int) {
	if expiresIn <= 0 {
		return
	}
	now := time.Now()
	writeExpiry(store, profileID, tokenExpiry{
		TokenSHA256: tokenHash(token), ExpiresAt: now.Add(time.Duration(expiresIn) * time.Second), CheckedAt: now,
	})
}

// RecordCheck notes that the gateway has just accepted token.
func RecordCheck(store Store, profileID, token string) {
	if entry, ok := readExpiry(store, profileID, token); ok {
		entry.CheckedAt = time.Now()
		writeExpiry(store, profileID, entry)
	}
}

func readExpiry(store Store, profileID, token string) (tokenExpiry, bool) {
	var entry tokenExpiry
	value, err := store.Get(profileID, secrets.AgentTokenExpiry)
	if err != nil || json.Unmarshal([]byte(value), &entry) != nil {
		return entry, false
	}
	return entry, entry.TokenSHA256 == tokenHash(token)
}

// writeExpiry ignores failures: without the entry the token is validated again.
func writeExpiry(store Store, profileID string, entry tokenExpiry) {
	if body, err := json.Marshal(entry); err == nil {
		_ = store.Set(profileID, secrets.AgentTokenExpiry, string(body))
	}
}

func tokenHash(token string) string {
	digest := sha256.Sum256([]byte(token))
	return hex.EncodeToString(digest[:])
}
