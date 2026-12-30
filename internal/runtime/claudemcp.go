package runtime

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/maximhq/bifrost/cli/internal/mcp"
)

// MCPServer is the gateway's MCP server, whose headers come from the credential
// command. Without a command it needs no header.
func MCPServer(baseURL string, command []string) (mcp.Server, error) {
	helper := ""
	if len(command) > 0 {
		helper = BuildCommandString(append(slices.Clone(command), "--format=headers")...)
	}
	return mcp.Gateway(baseURL, helper)
}

// writeClaudeMCP writes the --mcp-config file of a launch into dir.
func writeClaudeMCP(spec LaunchSpec, dir string) (string, error) {
	command, err := launchAuthCommand(spec)
	if err != nil {
		return "", err
	}
	server, err := MCPServer(spec.BaseURL, command)
	if err != nil {
		return "", err
	}
	body, err := server.Config()
	if err != nil {
		return "", fmt.Errorf("encode temporary Claude MCP config: %w", err)
	}
	path := filepath.Join(dir, "mcp.json")
	if err := os.WriteFile(path, body, 0o600); err != nil {
		return "", fmt.Errorf("write temporary Claude MCP config: %w", err)
	}
	return path, nil
}
