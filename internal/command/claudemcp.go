package command

import (
	"context"
	"errors"
	"fmt"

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
	server, err := runtime.MCPServer(env.Client.BaseURL, command)
	if err == nil {
		err = mcp.AddUser(ctx, r.runClaude, server, ownedMCPServers(receipt, receiptPath))
	}
	switch {
	case errors.Is(err, mcp.ErrNotOurs):
		_, _ = fmt.Fprintf(r.Out, "MCP: kept your user-scope server, because %v.\n", err)
	case err != nil:
		_, _ = fmt.Fprintf(r.ErrOut, "warning: MCP server not saved in Claude Code: %v\n", err)
	default:
		receipt.MCPServer = &server
		_, _ = fmt.Fprintf(r.Out, "MCP: Claude Code has the gateway's MCP server '%s' in every project.\n", mcp.Name)
	}
}

// ownedMCPServers lists what this and other contexts' configure saved.
func ownedMCPServers(receipt *configReceipt, receiptPath string) []mcp.Server {
	// An unreadable receipt of another context only makes its server count as the user's.
	others, _ := otherReceipts(receiptPath, "claude", receipt.Files[0].Path)
	var owned []mcp.Server
	for _, each := range append(others, receipt) {
		if each.MCPServer != nil {
			owned = append(owned, *each.MCPServer)
		}
	}
	return owned
}

// removeClaudeMCP removes the server that configure saved, unless it changed.
func (r *Runner) removeClaudeMCP(ctx context.Context, receipt *configReceipt) {
	if r.runClaude == nil || receipt.MCPServer == nil {
		return
	}
	err := mcp.RemoveUser(ctx, r.runClaude, *receipt.MCPServer)
	if err != nil && !errors.Is(err, mcp.ErrNotOurs) {
		_, _ = fmt.Fprintf(r.ErrOut, "warning: MCP server not removed: %v. Run: claude mcp remove -s user %s\n", err, mcp.Name)
	}
}
