package app

import (
	"fmt"
	"strings"

	"github.com/maximhq/bifrost/cli/internal/client"
	"github.com/maximhq/bifrost/cli/internal/config"
	"github.com/maximhq/bifrost/cli/internal/envvar"
	"github.com/maximhq/bifrost/cli/internal/resolve"
	"github.com/maximhq/bifrost/cli/internal/secrets"
	"github.com/maximhq/bifrost/cli/internal/ui/tui"
)

// contextUse says which context the launcher works on, and so what it saves.
type contextUse int

const (
	// currentContext is the current one: its choices also become the defaults.
	currentContext contextUse = iota
	// namedContext is one that --context or BIFROST_CONTEXT names: only that
	// context changes.
	namedContext
	// noContext is a gateway URL alone: nothing is stored or read.
	noContext
)

// overrides are what the flags and the environment put over the context. An
// edit of a value drops its override until the launcher closes.
type overrides struct {
	gateway, model resolve.Value
	// exported reports that the exported credentials still apply.
	exported bool
}

// selectContext returns the context to work on. A missing one is an error.
func (a *App) selectContext() (*config.Profile, contextUse, resolve.Value, error) {
	gateway := resolve.Override(a.opts.BaseURL, "--base-url", envvar.BaseURL)
	switch {
	case strings.TrimSpace(a.opts.ContextName) != "":
		profile, err := resolve.Context(a.state, a.opts.ContextName, gateway.Value)
		return profile, namedContext, gateway, err
	case gateway.Value != "":
		return &config.Profile{}, noContext, gateway, nil
	}
	return a.getOrCreateProfile(), currentContext, gateway, nil
}

// gatewayURL is the URL in effect.
func (l *launcher) gatewayURL() string {
	if l.overrides.gateway.Value != "" {
		return l.overrides.gateway.Value
	}
	return resolve.StoredGateway(l.profile, l.app.configuredBaseURL)
}

// configuredBaseURL is the base_url of the launcher's config file.
func (a *App) configuredBaseURL() string {
	if a.cfgFile == nil {
		return ""
	}
	return a.cfgFile.BaseURL
}

// model is the model in effect.
func (l *launcher) model() string {
	if l.overrides.model.Value != "" {
		return l.overrides.model.Value
	}
	return resolve.StoredModel(l.profile)
}

// exportedValue returns the variable's value while exported credentials apply.
func (l *launcher) exportedValue(variable string) string {
	if !l.overrides.exported {
		return ""
	}
	return resolve.Override(nil, "", variable).Value
}

// virtualKeyInEffect is the exported key, else the stored one.
func (l *launcher) virtualKeyInEffect() string {
	if key := l.exportedValue(envvar.VirtualKey); key != "" {
		return key
	}
	return l.virtualKey
}

// sessionSecret returns one secret of the SSO session. applies says whether the
// exported one still counts.
func (l *launcher) sessionSecret(applies bool, kind secrets.Kind, variable string) (string, error) {
	if !applies {
		variable = ""
	}
	profile := l.profile
	if l.use == noContext {
		profile = nil
	}
	return resolve.Secret(l.app.agentSessionStore(), profile, kind, variable)
}

// credentialsFor returns the credentials of a request to baseURL with
// virtualKey. The session goes only to the URL in effect, never to a typed one.
// A typed key is a choice, so the exported credentials do not apply to it.
// What could not be read is left out and reported.
func (l *launcher) credentialsFor(baseURL, virtualKey string) (client.Credentials, error) {
	exported := l.overrides.exported && virtualKey == l.virtualKeyInEffect()
	credentials := client.Credentials{VirtualKey: virtualKey}
	if exported {
		credentials.Order = resolve.Order()
	}
	if strings.TrimSpace(baseURL) != strings.TrimSpace(l.gatewayURL()) {
		return credentials, nil
	}
	token, err := l.sessionSecret(exported, secrets.AgentToken, envvar.AgentToken)
	if err != nil {
		return credentials, err
	}
	credentials.AgentToken = token
	credentials.AgentVirtualKeyID, err = l.sessionSecret(exported, secrets.AgentVirtualKeyID, envvar.AgentVirtualKeyID)
	return credentials, err
}

// credentials are the ones in effect, warning about what cannot be read.
func (l *launcher) credentials() client.Credentials {
	credentials, err := l.credentialsFor(l.gatewayURL(), l.virtualKeyInEffect())
	if err != nil {
		_, _ = fmt.Fprintf(l.app.errOut, "warning: %v\n", err)
	}
	return credentials
}

// sources names what overrides each value on the Ready screen.
func (l *launcher) sources() tui.Sources {
	sources := tui.Sources{BaseURL: l.overrides.gateway.Source, Model: l.overrides.model.Source}
	if l.exportedValue(envvar.VirtualKey) != "" {
		sources.VirtualKey = envvar.VirtualKey
	}
	if l.exportedValue(envvar.AgentToken) != "" {
		sources.SSO = envvar.AgentToken
	}
	return sources
}
