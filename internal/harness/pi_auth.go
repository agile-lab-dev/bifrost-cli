package harness

import (
	_ "embed"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/maximhq/bifrost/cli/internal/config"
)

// PiExtensionName is the file of the extension that supplies Pi's credential.
const PiExtensionName = "bifrost-auth.ts"

// piPlaceholderKey is the models.json key of the bifrost provider. Pi needs one to
// offer its models at startup; the extension replaces it on every request.
const piPlaceholderKey = "bifrost-extension"

//go:embed pi_auth.ts
var piExtension string

// writePiExtension writes the extension with the command that prints the
// credential. A launch passes none here: its command is in the environment.
func writePiExtension(path string, command []string) error {
	if command == nil {
		command = []string{}
	}
	encoded, err := json.Marshal(command)
	if err != nil {
		return err
	}
	body := strings.Replace(piExtension, "const configured: string[] = [];", "const configured: string[] = "+string(encoded)+";", 1)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return config.WriteAtomic(path, []byte(body), 0o600)
}
