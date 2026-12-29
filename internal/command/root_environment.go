package command

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/maximhq/bifrost/cli/internal/agentapi"
	"github.com/maximhq/bifrost/cli/internal/browserauth"
	"github.com/maximhq/bifrost/cli/internal/client"
	"github.com/maximhq/bifrost/cli/internal/config"
	"github.com/maximhq/bifrost/cli/internal/envvar"
	"github.com/maximhq/bifrost/cli/internal/output"
	"github.com/maximhq/bifrost/cli/internal/secrets"
	"github.com/maximhq/bifrost/cli/internal/sessionauth"
)

// environment contains the resolved gateway and authentication context.
type environment struct {
	State       *config.State
	StatePath   string
	Profile     *config.Profile
	Client      *client.Client
	Output      output.Format
	ProfileID   string
	VirtualKey  string
	Quiet       bool
	BrowserAuth *browserauth.Client
	AgentAPI    *agentapi.Client
}

// resolveEnvironment loads the selected profile and its independent credentials.
func (r *Runner) resolveEnvironment(options globalOptions, requirements credentialRequirements) (*environment, error) {
	format, err := output.ParseFormat(options.Output)
	if err != nil {
		return nil, err
	}
	if r.checkOnly {
		return &environment{Output: format, State: &config.State{}, Profile: &config.Profile{}, Client: &client.Client{}}, nil
	}
	statePath, err := r.resolveStatePath()
	if err != nil {
		return nil, err
	}
	state, err := config.LoadState(statePath)
	if err != nil {
		return nil, err
	}
	// --base-url without an explicit --context overrides only the
	// destination, not which profile's credentials to use. Loading the
	// implicit/default profile's credentials in that case would send them
	// to whatever host --base-url names, so treat the request as ad hoc
	// instead: no stored profile is selected, and resolveSecret below then
	// only honors an explicit environment-variable credential (CWE-200).
	adHocBaseURL := strings.TrimSpace(options.ContextName) == "" && strings.TrimSpace(options.BaseURL) != ""
	var profile *config.Profile
	if !adHocBaseURL {
		profile = selectProfile(state, options.ContextName)
		if strings.TrimSpace(options.ContextName) != "" && profile == nil {
			return nil, errorsForMissingContext(options.ContextName)
		}
	}
	profileID := "default"
	if profile != nil {
		profileID = profile.ID
	}
	baseURL := strings.TrimSpace(options.BaseURL)
	if baseURL == "" && profile != nil {
		baseURL = strings.TrimSpace(profile.BaseURL)
	}
	if baseURL == "" {
		if configPath, pathErr := config.DefaultConfigPath(); pathErr == nil {
			if fileConfig, _, loadErr := config.LoadFile(configPath); loadErr == nil && fileConfig != nil {
				baseURL = strings.TrimSpace(fileConfig.BaseURL)
			}
		}
	}
	if baseURL == "" {
		return nil, errors.New("no gateway URL configured; use 'bifrost context add <name> --base-url <url>' or --base-url")
	}

	var virtualKey, managementKey, sessionToken, agentToken, agentVirtualKeyID string
	load := func(required credentialRequirements, destination *string, kind secrets.Kind, environmentName string) error {
		if requirements&required == 0 {
			return nil
		}
		value, loadErr := r.resolveSecret(profile, profileID, kind, environmentName)
		// Without a keyring, a virtual key from the environment is enough.
		agentSecret := kind == secrets.AgentToken || kind == secrets.AgentVirtualKeyID
		if loadErr != nil && agentSecret && hasEnvironmentVirtualKey() {
			return nil
		}
		if loadErr == nil {
			*destination = value
		}
		return loadErr
	}
	for _, item := range []struct {
		required    credentialRequirements
		destination *string
		kind        secrets.Kind
		environment string
	}{
		{credentialVirtualKey, &virtualKey, secrets.VirtualKey, envvar.VirtualKey},
		{credentialManagementKey, &managementKey, secrets.ManagementKey, envvar.ManagementKey},
		{credentialSessionToken, &sessionToken, secrets.SessionToken, envvar.SessionToken},
		{credentialAgentToken, &agentToken, secrets.AgentToken, envvar.AgentToken},
		{credentialAgentVirtualKeyID, &agentVirtualKeyID, secrets.AgentVirtualKeyID, envvar.AgentVirtualKeyID},
	} {
		if err := load(item.required, item.destination, item.kind, item.environment); err != nil {
			return nil, err
		}
	}
	api := client.New(baseURL, client.Credentials{
		VirtualKey: virtualKey, ManagementKey: managementKey, SessionToken: sessionToken,
		AgentToken: agentToken, AgentVirtualKeyID: agentVirtualKeyID,
	}, options.Timeout)
	if r.HTTPClient != nil {
		api.HTTPClient = r.HTTPClient
	}
	api.UserAgent = "bifrost-cli/" + r.Build.Version
	browserClient := &browserauth.Client{BaseURL: baseURL, HTTPClient: api.HTTPClient, UserAgent: api.UserAgent, Version: r.Build.Version, OpenBrowser: r.OpenBrowser}
	if profile != nil {
		refresher := sessionauth.Refresher{
			Store: r.Secrets, ProfileID: profileID, StatePath: statePath, Client: browserClient,
		}
		api.RefreshAgentToken = refresher.Refresh
	}
	if options.Debug {
		api.DebugWriter = r.ErrOut
	}
	return &environment{
		State: state, StatePath: statePath, Profile: profile, Client: api, Output: format, ProfileID: profileID,
		VirtualKey: virtualKey, Quiet: options.Quiet, BrowserAuth: browserClient, AgentAPI: agentapi.New(api),
	}, nil
}

// resolveSecret applies environment-over-keyring precedence for one credential.
func (r *Runner) resolveSecret(profile *config.Profile, profileID string, kind secrets.Kind, environmentName string) (string, error) {
	if value := strings.TrimSpace(os.Getenv(environmentName)); value != "" {
		return value, nil
	}
	if profile == nil {
		return "", nil
	}
	value, err := r.Secrets.Get(profileID, kind)
	if err != nil {
		return "", fmt.Errorf("load %s for context %q: %w", kind, profileID, err)
	}
	return value, nil
}

// resolveStatePath returns an explicit test path or the normal user state path.
func (r *Runner) resolveStatePath() (string, error) {
	if path := strings.TrimSpace(r.StatePath); path != "" {
		return path, nil
	}
	if path := strings.TrimSpace(os.Getenv(envvar.StatePath)); path != "" {
		return path, nil
	}
	return config.DefaultStatePath()
}

// selectProfile chooses an explicit, current, or first available profile.
func selectProfile(state *config.State, name string) *config.Profile {
	if strings.TrimSpace(name) != "" {
		return state.ResolveProfile(strings.TrimSpace(name))
	}
	if state.LastProfileID != "" {
		if profile := state.ProfileByID(state.LastProfileID); profile != nil {
			return profile
		}
	}
	if len(state.Profiles) > 0 {
		return &state.Profiles[0]
	}
	return nil
}

// environmentDefault returns an environment value or a fallback.
func environmentDefault(name, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(name)); value != "" {
		return value
	}
	return fallback
}
