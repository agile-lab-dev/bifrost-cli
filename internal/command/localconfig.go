package command

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/maximhq/bifrost/cli/internal/apis"
	"github.com/maximhq/bifrost/cli/internal/client"
	"github.com/maximhq/bifrost/cli/internal/config"
	"github.com/maximhq/bifrost/cli/internal/output"
	"github.com/maximhq/bifrost/cli/internal/sessionauth"
)

// runLocalConfig gets and mutates non-secret values in the selected context.
func (r *Runner) runLocalConfig(ctx context.Context, env *environment, args []string) error {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		_, err := fmt.Fprint(r.Out, `Usage:
  bifrost config get [base-url|default-model|context]
  bifrost config set <base-url|default-model> <value>
  bifrost config unset <default-model>
`)
		return err
	}
	if env.Profile == nil {
		return fmt.Errorf("local config requires a named context")
	}
	switch args[0] {
	case "get":
		return r.getLocalConfig(env, args[1:])
	case "set":
		return r.setLocalConfig(ctx, env, args[1:])
	case "unset":
		return r.unsetLocalConfig(env, args[1:])
	default:
		return fmt.Errorf("unknown config action %q", args[0])
	}
}

// getLocalConfig prints either one value or all selected-context metadata.
func (r *Runner) getLocalConfig(env *environment, args []string) error {
	values := map[string]any{
		"context": env.Profile.ID, "base-url": apis.StripUserInfo(env.Profile.BaseURL), "default-model": env.Profile.DefaultModel,
	}
	if len(args) > 1 {
		return fmt.Errorf("usage: bifrost config get [key]")
	}
	if len(args) == 1 && values[args[0]] == nil {
		return fmt.Errorf("unknown config key %q", args[0])
	}
	if err := r.stop(); err != nil {
		return err
	}
	if len(args) == 1 {
		_, err := fmt.Fprintln(r.Out, values[args[0]])
		return err
	}
	body, err := json.Marshal(values)
	if err != nil {
		return err
	}
	return output.Print(r.Out, body, env.Output)
}

// setLocalConfig validates and persists one selected-context value.
func (r *Runner) setLocalConfig(ctx context.Context, env *environment, args []string) error {
	if len(args) != 2 {
		return fmt.Errorf("usage: bifrost config set <base-url|default-model> <value>")
	}
	value := strings.TrimSpace(args[1])
	if value == "" {
		return fmt.Errorf("config value cannot be empty")
	}
	if args[0] != "base-url" && args[0] != "default-model" {
		return fmt.Errorf("unknown or read-only config key %q", args[0])
	}
	if err := r.stop(); err != nil {
		return err
	}
	if args[0] == "base-url" {
		if err := r.changeBaseURL(ctx, env, strings.TrimRight(value, "/")); err != nil {
			return err
		}
	} else {
		env.Profile.DefaultModel = value
	}
	if err := config.SaveState(env.StatePath, env.State); err != nil {
		return err
	}
	_, err := fmt.Fprintf(r.Out, "Set %s for context %q.\n", args[0], env.Profile.Name)
	return err
}

// changeBaseURL signs out of Enterprise SSO at the gateway that issued the
// session, so that the new one never receives its token. An error means the URL
// stays as it was; a failed revocation is only warned about.
func (r *Runner) changeBaseURL(ctx context.Context, env *environment, baseURL string) error {
	if baseURL == strings.TrimRight(strings.TrimSpace(env.Profile.BaseURL), "/") {
		return nil
	}
	if _, err := client.BuildEndpoint(baseURL, "/", nil); err != nil {
		return err // before the session is lost to a typo
	}
	gateway := *env.BrowserAuth
	gateway.BaseURL = env.Profile.BaseURL // --base-url may name another one
	err := sessionauth.Authenticator{Store: r.Secrets, ProfileID: env.ProfileID, Client: &gateway}.Logout(ctx)
	var revocationErr *sessionauth.RevocationError
	if err != nil && !errors.As(err, &revocationErr) {
		return err
	}
	if err != nil {
		_, _ = fmt.Fprintf(r.ErrOut, "warning: %v\n", err)
	}
	env.Profile.BaseURL = baseURL
	return nil
}

// unsetLocalConfig clears an optional selected-context value.
func (r *Runner) unsetLocalConfig(env *environment, args []string) error {
	if len(args) != 1 || args[0] != "default-model" {
		return fmt.Errorf("usage: bifrost config unset default-model")
	}
	if err := r.stop(); err != nil {
		return err
	}
	env.Profile.DefaultModel = ""
	if err := config.SaveState(env.StatePath, env.State); err != nil {
		return err
	}
	_, err := fmt.Fprintf(r.Out, "Unset default-model for context %q.\n", env.Profile.Name)
	return err
}
