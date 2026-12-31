package command

import (
	"encoding/json"
	"time"

	"github.com/maximhq/bifrost/cli/internal/sessionauth"
)

// printTokenJSON writes token and, for an SSO token, its recorded expiry.
func (r *Runner) printTokenJSON(env *environment, token string, isVirtualKey bool) error {
	printed := map[string]string{"token": token}
	if !isVirtualKey {
		if expiresAt, ok := sessionauth.Expiry(r.Secrets, env.ProfileID, token); ok {
			printed["expires_at"] = expiresAt.UTC().Format(time.RFC3339)
		}
	}
	return json.NewEncoder(r.Out).Encode(printed)
}
