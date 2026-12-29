package command

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/maximhq/bifrost/cli/internal/envvar"
	"github.com/maximhq/bifrost/cli/internal/harness"
	"github.com/maximhq/bifrost/cli/internal/runtime"
	"github.com/maximhq/bifrost/cli/internal/secrets"
)

// configureCredential returns how configure lets agent authenticate: a token
// helper command, a credential command, or neither to store the virtual key.
func (r *Runner) configureCredential(env *environment, agent harness.Harness) (string, []string, error) {
	if agent.WriteCommandConfig != nil {
		command, err := r.configureCommand(env, agent)
		return "", command, err
	}
	helper, err := r.configureHelper(env, agent)
	return helper, nil, err
}

// configureCommand returns the credential command that configure stores. It
// fails without a session or a virtual key.
func (r *Runner) configureCommand(env *environment, agent harness.Harness) ([]string, error) {
	// The command prints the context's credential, which must only reach the
	// context's gateway.
	if env.Profile != nil && !sameURL(env.Client.BaseURL, env.Profile.BaseURL) {
		return nil, fmt.Errorf("%s cannot be configured with --base-url other than the URL of context %q; omit --context or --base-url", agent.Label, env.ProfileID)
	}
	signedIn, err := r.hasContextSession(env)
	if err != nil && !hasEnvironmentVirtualKey() {
		return nil, err
	}
	if !signedIn && requireVirtualKey(env) != nil {
		return nil, errNoInferenceCredential
	}
	executable, err := os.Executable()
	if err != nil {
		return nil, fmt.Errorf("resolve Bifrost executable for %s authentication: %w", agent.Label, err)
	}
	// Both flags are set so that BIFROST_CONTEXT and BIFROST_BASE_URL, which a
	// Bifrost session sets, cannot send a credential elsewhere.
	if env.Profile == nil {
		// Without a context the command reads no stored credential.
		return runtime.AuthCommand(executable, "", env.Client.BaseURL), nil
	}
	// An empty URL is the context's own.
	return runtime.AuthCommand(executable, env.ProfileID, ""), nil
}

// hasEnvironmentVirtualKey reports whether the environment supplies a virtual
// key, which makes an unreadable SSO session count as signed out.
func hasEnvironmentVirtualKey() bool {
	return strings.TrimSpace(os.Getenv(envvar.VirtualKey)) != ""
}

// sameURL reports whether two gateway URLs differ only in trailing slashes.
func sameURL(a, b string) bool {
	return strings.TrimRight(a, "/") == strings.TrimRight(b, "/")
}

// errNoInferenceCredential names both ways to get a credential.
var errNoInferenceCredential = errors.New("a credential is required; run 'bifrost auth login' or 'bifrost auth set-virtual-key'")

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
			return "", errNoInferenceCredential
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
	if env.Profile == nil || !sameURL(env.Client.BaseURL, env.Profile.BaseURL) {
		return false, nil
	}
	token, err := r.Secrets.Get(env.ProfileID, secrets.AgentToken)
	if err != nil {
		return false, fmt.Errorf("load Enterprise SSO session: %w", err)
	}
	return strings.TrimSpace(token) != "", nil
}
