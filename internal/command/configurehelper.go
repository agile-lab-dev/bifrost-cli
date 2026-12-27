package command

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/maximhq/bifrost/cli/internal/harness"
	"github.com/maximhq/bifrost/cli/internal/runtime"
	"github.com/maximhq/bifrost/cli/internal/secrets"
)

// configureHelper returns the token helper that configure stores for agent, or
// "" when it stores the virtual key. It fails when there is neither.
func (r *Runner) configureHelper(env *environment, agent harness.Harness) (string, error) {
	if agent.WriteHelperConfig == nil {
		return "", requireVirtualKey(env)
	}
	signedIn, err := r.hasContextSession(env)
	if err != nil {
		return "", err
	}
	if !signedIn {
		if requireVirtualKey(env) != nil {
			return "", errors.New("a credential is required; run 'bifrost auth login' or 'bifrost auth set-virtual-key'")
		}
		return "", nil
	}
	executable, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("resolve Bifrost executable for %s authentication: %w", agent.Label, err)
	}
	return runtime.BuildCommandString(executable, "--context", env.ProfileID, "auth", "print-token"), nil
}

// hasContextSession reports whether the context stores an SSO session for the
// gateway being configured. A helper reads that session later, so a token from
// the environment does not count.
func (r *Runner) hasContextSession(env *environment) (bool, error) {
	if env.Profile == nil || strings.TrimRight(env.Client.BaseURL, "/") != strings.TrimRight(env.Profile.BaseURL, "/") {
		return false, nil
	}
	token, err := r.Secrets.Get(env.ProfileID, secrets.AgentToken)
	if err != nil {
		return false, fmt.Errorf("load Enterprise SSO session: %w", err)
	}
	return strings.TrimSpace(token) != "", nil
}
