package resolve

import (
	"fmt"

	"github.com/maximhq/bifrost/cli/internal/client"
	"github.com/maximhq/bifrost/cli/internal/config"
	"github.com/maximhq/bifrost/cli/internal/envvar"
	"github.com/maximhq/bifrost/cli/internal/secrets"
)

// Store reads the secrets of a context.
type Store interface {
	Get(profileID string, kind secrets.Kind) (string, error)
}

// Secret returns the credential of one kind: the environment variable, then the
// keyring of profile. An empty variable skips the environment, and without a
// profile the keyring is not read.
func Secret(store Store, profile *config.Profile, kind secrets.Kind, variable string) (string, error) {
	if value := Override(nil, "", variable).Value; value != "" {
		return value, nil
	}
	if profile == nil {
		return "", nil
	}
	value, err := store.Get(profile.ID, kind)
	if err != nil {
		return "", fmt.Errorf("load %s for context %q: %w", kind, profile.ID, err)
	}
	return value, nil
}

// Order is the inference order of the credentials the environment supplies: an
// exported virtual key beats a stored session, and an exported token beats both.
func Order() client.InferenceOrder {
	if Override(nil, "", envvar.VirtualKey).Value != "" && Override(nil, "", envvar.AgentToken).Value == "" {
		return client.VirtualKeyFirst
	}
	return client.SSOFirst
}
