package command

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/maximhq/bifrost/cli/internal/mcp"
	"github.com/maximhq/bifrost/cli/internal/runtime"
)

// saveClaudeMCP saves the gateway's MCP server for every Claude Code session and
// records it in receipt. A failure only warns: the configuration works without it.
func (r *Runner) saveClaudeMCP(ctx context.Context, env *environment, command []string, receipt *configReceipt, receiptPath string) {
	if r.runClaude == nil {
		return
	}
	if mcp.Managed() {
		_, _ = fmt.Fprintln(r.Out, mcp.ManagedNotice)
		return
	}
	configDir, err := claudeConfigDir()
	var server mcp.Server
	if err == nil {
		server, err = runtime.MCPServer(env.Client.BaseURL, command)
	}
	if err == nil {
		err = mcp.AddUser(ctx, r.runClaude, configDir, server, ownedMCPServers(receipt, receiptPath))
	}
	switch {
	case errors.Is(err, mcp.ErrNotOurs):
		_, _ = fmt.Fprintf(r.Out, "MCP: kept your user-scope server, because %v.\n", err)
	case err != nil:
		_, _ = fmt.Fprintf(r.ErrOut, "warning: MCP server not saved in Claude Code: %v\n", err)
	default:
		if receipt.MCPServers == nil {
			receipt.MCPServers = map[string]mcp.Server{}
		}
		receipt.MCPServers[configDir] = server
		_, _ = fmt.Fprintf(r.Out, "MCP: saved the gateway's MCP server '%s' in Claude Code's user scope.\n", mcp.Name)
	}
}

// claudeConfigDir is CLAUDE_CONFIG_DIR as an absolute path, or "" without one.
func claudeConfigDir() (string, error) {
	dir := os.Getenv("CLAUDE_CONFIG_DIR")
	if dir == "" {
		return "", nil
	}
	absolute, err := filepath.Abs(dir)
	if err != nil {
		return "", fmt.Errorf("resolve CLAUDE_CONFIG_DIR: %w", err)
	}
	return absolute, nil
}

// claudeReceipts are the other contexts' receipts of receipt's settings file.
// An unreadable one only makes its server count as the user's.
func claudeReceipts(receipt *configReceipt, receiptPath string) []*configReceipt {
	others, _ := otherReceipts(receiptPath, "claude", receipt.Files[0].Path)
	return others
}

// ownedMCPServers lists what this and other contexts' configure saved.
func ownedMCPServers(receipt *configReceipt, receiptPath string) []mcp.Server {
	var owned []mcp.Server
	for _, each := range append(claudeReceipts(receipt, receiptPath), receipt) {
		owned = slices.AppendSeq(owned, maps.Values(each.MCPServers))
	}
	return owned
}

// removeClaudeMCP removes the servers that configure saved, unless they changed,
// and names the other contexts that have to be configured again.
func (r *Runner) removeClaudeMCP(ctx context.Context, receipt *configReceipt, receiptPath string) {
	if r.runClaude == nil {
		return
	}
	for configDir, server := range receipt.MCPServers {
		removed, err := mcp.RemoveUser(ctx, r.runClaude, configDir, server)
		switch {
		case errors.Is(err, mcp.ErrNotOurs):
			_, _ = fmt.Fprintf(r.Out, "MCP: kept your user-scope server '%s', because it changed since configure.\n", mcp.Name)
		case err != nil:
			_, _ = fmt.Fprintf(r.ErrOut, "warning: MCP server not removed: %v. Run: %s\n", err, mcp.ManualCommand(configDir, "mcp", "remove", "-s", "user", mcp.Name))
		}
		if !removed {
			continue
		}
		for _, other := range claudeReceipts(receipt, receiptPath) {
			if _, ok := other.MCPServers[configDir]; ok {
				_, _ = fmt.Fprintf(r.Out, "MCP: context %q is still configured; run 'bifrost --context %s configure claude' to restore its MCP server.\n", other.ContextID, other.ContextID)
			}
		}
	}
}
