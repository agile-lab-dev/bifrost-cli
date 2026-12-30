package harness

import (
	"bytes"
	"errors"
	"fmt"

	"github.com/maximhq/bifrost/cli/internal/config"
	"github.com/pelletier/go-toml/v2"
)

// utf8BOM may start a Codex config: Codex skips it, go-toml rejects it.
var utf8BOM = []byte("\ufeff")

// parseTOML decodes data, which the line editor cannot validate itself. path
// only names the file in the error.
func parseTOML(path string, data []byte) (map[string]any, error) {
	var parsed map[string]any
	err := toml.Unmarshal(data, &parsed)
	var decodeErr *toml.DecodeError
	if errors.As(err, &decodeErr) {
		line, _ := decodeErr.Position()
		return nil, fmt.Errorf("%s is not valid TOML at line %d: %w", path, line, err)
	}
	if err != nil {
		return nil, fmt.Errorf("%s is not valid TOML: %w", path, err)
	}
	return parsed, nil
}

// writeTOMLEdit writes edit(data) to target, unless data, read from source, or
// the result is not valid TOML, or the result does not select provider. An
// empty provider is not checked. Errors name source.
func writeTOMLEdit(source, target string, data []byte, provider string, edit func([]byte) []byte) error {
	text, hasBOM := bytes.CutPrefix(data, utf8BOM)
	if _, err := parseTOML(source, text); err != nil {
		return fmt.Errorf("fix it and retry, nothing was changed: %w", err)
	}
	out := edit(text)
	parsed, err := parseTOML(source, out)
	if err != nil {
		// Only the parser's reason: its line is in the result, which the user never sees.
		return fmt.Errorf("nothing was changed: Bifrost cannot edit %s and keep it valid TOML (%w); "+
			"declare model_providers.bifrost as a [table] or remove it", source, errors.Unwrap(err))
	}
	if provider != "" && parsed["model_provider"] != provider {
		return fmt.Errorf("nothing was changed: editing %s would not select model_provider %q", source, provider)
	}
	if hasBOM {
		out = append(bytes.Clone(utf8BOM), out...)
	}
	return config.WriteAtomic(target, out, 0o600)
}
