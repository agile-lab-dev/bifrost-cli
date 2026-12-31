package command

import (
	"errors"
	"os"
	"strings"

	"github.com/maximhq/bifrost/cli/internal/agentapi"
	"github.com/maximhq/bifrost/cli/internal/browserauth"
	"github.com/maximhq/bifrost/cli/internal/client"
	"github.com/maximhq/bifrost/cli/internal/config"
	"github.com/maximhq/bifrost/cli/internal/envvar"
	"github.com/maximhq/bifrost/cli/internal/output"
	"github.com/maximhq/bifrost/cli/internal/resolve"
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
	profile, err := resolve.Context(state, options.ContextName, resolve.Override(options.BaseURL, "--base-url", envvar.BaseURL).Value)
	if err != nil {
		return nil, err
	}
	profileID := "default"
	if profile != nil {
		profileID = profile.ID
	}
	baseURL := resolve.Gateway(options.BaseURL, profile, configuredBaseURL).Value
	if baseURL == "" {
		return nil, errors.New("no gateway URL configured; use 'bifrost context add <name> --base-url <url>' or --base-url")
	}

	var virtualKey, managementKey, sessionToken, agentToken, agentVirtualKeyID string
	load := func(required credentialRequirements, destination *string, kind secrets.Kind, environmentName string) error {
		if requirements&required == 0 {
			return nil
		}
		value, loadErr := resolve.Secret(r.Secrets, profile, kind, environmentName)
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
		AgentToken: agentToken, AgentVirtualKeyID: agentVirtualKeyID, Order: resolve.Order(),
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

// configuredBaseURL is the base_url of config.json, or "" when it cannot be read.
func configuredBaseURL() string {
	if file, _ := defaultConfigFile(); file != nil {
		return file.BaseURL
	}
	return ""
}

// defaultConfigFile reads config.json and returns it with its path, or nil when
// it cannot be read.
func defaultConfigFile() (*config.FileConfig, string) {
	path, err := config.DefaultConfigPath()
	if err != nil {
		return nil, ""
	}
	file, _, err := config.LoadFile(path)
	if err != nil {
		return nil, ""
	}
	return file, path
}

// resolveStatePath returns an explicit test path or the normal user state path.
func (r *Runner) resolveStatePath() (string, error) {
	if path := strings.TrimSpace(r.StatePath); path != "" {
		return path, nil
	}
	return resolve.StatePath()
}

// selectProfile chooses an explicit, current, or first available profile.
func selectProfile(state *config.State, name string) *config.Profile {
	profile, _ := resolve.Context(state, name, "")
	return profile
}

// environmentDefault returns an environment value or a fallback.
func environmentDefault(name, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(name)); value != "" {
		return value
	}
	return fallback
}
