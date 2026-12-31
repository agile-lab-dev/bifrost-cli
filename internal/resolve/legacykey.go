package resolve

import (
	"fmt"
	"io"
	"strings"

	"github.com/maximhq/bifrost/cli/internal/config"
	"github.com/maximhq/bifrost/cli/internal/secrets"
)

// KeyStore reads and writes the secrets of a context.
type KeyStore interface {
	Store
	Set(profileID string, kind secrets.Kind, value string) error
}

// DefaultContext is the context that the legacy config.json describes.
func DefaultContext(baseURL string) config.Profile {
	return config.Profile{ID: "default", Name: "Default", BaseURL: strings.TrimSpace(baseURL)}
}

// VirtualKey returns the stored virtual key of a context. When none is stored,
// it first moves there the legacy virtual_key of file, which path holds. A nil
// file moves nothing. A failed write only warns, and a key that is not stored
// stays in the config file.
func VirtualKey(store KeyStore, profileID string, file *config.FileConfig, path string, warnings io.Writer) (string, error) {
	stored, err := store.Get(profileID, secrets.VirtualKey)
	if err != nil || stored != "" || file == nil {
		return stored, err
	}
	key := strings.TrimSpace(file.VirtualKey)
	if key == "" {
		return "", nil
	}
	if err := store.Set(profileID, secrets.VirtualKey, key); err != nil {
		_, _ = fmt.Fprintf(warnings, "warning: %v\n", err)
		return "", nil
	}
	file.VirtualKey = ""
	if path != "" {
		if err := config.SaveConfig(path, file); err != nil {
			_, _ = fmt.Fprintf(warnings, "warning: save config after key migration: %v\n", err)
		}
	}
	return key, nil
}
