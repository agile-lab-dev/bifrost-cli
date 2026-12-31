// Package mcp gives a coding agent the gateway's MCP server, on a best-effort basis.
package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/maximhq/bifrost/cli/internal/apis"
	"github.com/maximhq/bifrost/cli/internal/harness"
)

// Name is what the gateway's server is called in Claude Code.
const Name = "bifrost"

// ManagedNotice says why no server is added under managed-mcp.json.
const ManagedNotice = "MCP: managed-mcp.json controls Claude Code's MCP servers; not adding '" + Name + "'."

// Run runs a claude command and returns its output, like (*exec.Cmd).Output.
type Run func(*exec.Cmd) ([]byte, error)

// Server is an HTTP MCP server entry of Claude Code. HeadersHelper is a command
// that prints the request headers, so the entry holds no credential.
type Server struct {
	Type          string `json:"type"`
	URL           string `json:"url"`
	HeadersHelper string `json:"headersHelper,omitempty"`
}

// Gateway is the MCP server of the gateway at baseURL.
func Gateway(baseURL, headersHelper string) (Server, error) {
	address, err := apis.BuildEndpoint(baseURL, "/mcp")
	if err != nil {
		return Server{}, fmt.Errorf("build MCP URL: %w", err)
	}
	return Server{Type: "http", URL: address, HeadersHelper: headersHelper}, nil
}

// Config is the --mcp-config content that gives one Claude Code run the server.
func (s Server) Config() ([]byte, error) {
	return json.Marshal(map[string]any{"mcpServers": map[string]Server{Name: s}})
}

// Managed reports whether an organization controls Claude Code's MCP servers.
// Claude Code then exits when it is given --mcp-config.
func Managed() bool {
	_, err := os.Stat(harness.ClaudeManagedFile(runtime.GOOS, "managed-mcp.json"))
	return err == nil
}

// host is what attach reaches outside the process.
type host struct {
	run     Run
	managed func() bool
}

// AttachBestEffort prepares the gateway's MCP server for a launch of h in dir,
// and reports whether the launch is to pass it to Claude Code. For other agents
// it prints manual instructions.
func AttachBestEffort(ctx context.Context, stdout, stderr io.Writer, h harness.Harness, baseURL, vk, dir string) bool {
	return attach(ctx, stdout, stderr, h, baseURL, vk, dir, host{run: (*exec.Cmd).Output, managed: Managed})
}

// attach is AttachBestEffort with its host passed in.
func attach(ctx context.Context, stdout, stderr io.Writer, h harness.Harness, baseURL, vk, dir string, on host) bool {
	server, err := Gateway(baseURL, "")
	if err != nil {
		fmt.Fprintf(stderr, "warning: invalid MCP URL: %v\n", err)
		return false
	}

	if !h.SupportsMCP {
		fmt.Fprintf(stdout, "MCP: %s has no native auto-attach yet. Use server URL: %s\n", h.Label, apis.StripUserInfo(server.URL))
		return false
	}

	if h.ID != "claude" {
		fmt.Fprintf(stdout, "MCP: manual setup for %s with URL %s\n", h.Label, apis.StripUserInfo(server.URL))
		if strings.TrimSpace(vk) != "" {
			fmt.Fprintf(stdout, "MCP: include header \"Authorization: Bearer <your-virtual-key>\" when connecting\n")
		}
		return false
	}

	removeSavedKey(ctx, stdout, stderr, on.run, dir)
	if on.managed() {
		fmt.Fprintln(stdout, ManagedNotice)
		return false
	}
	fmt.Fprintf(stdout, "MCP: this session has the gateway's MCP server '%s'.\n", Name)
	return true
}

// command runs a claude command in dir.
func command(ctx context.Context, run Run, dir string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "claude", args...)
	cmd.Dir = dir
	// A grandchild that keeps the output open must not outlast the timeout.
	cmd.WaitDelay = time.Second
	return run(cmd)
}
