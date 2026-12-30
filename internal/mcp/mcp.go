// Package mcp registers the gateway's MCP server with a coding agent, on a best-effort basis.
package mcp

import (
	"context"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"time"

	"github.com/bytedance/sonic"
	"github.com/maximhq/bifrost/cli/internal/apis"
	"github.com/maximhq/bifrost/cli/internal/harness"
)

// AttachBestEffort attempts to register the Bifrost MCP server with the harness.
// For Claude Code it auto-attaches via the CLI; for other harnesses it prints manual instructions.
// dir is where the harness runs: the worktree, when the agent starts in one.
func AttachBestEffort(ctx context.Context, stdout, stderr io.Writer, h harness.Harness, baseURL, vk, dir string) {
	attach(ctx, stdout, stderr, h, baseURL, vk, dir, (*exec.Cmd).Output)
}

// attach is AttachBestEffort with the way it runs claude passed in.
func attach(ctx context.Context, stdout, stderr io.Writer, h harness.Harness, baseURL, vk, dir string, run func(*exec.Cmd) ([]byte, error)) {
	mcpURL, err := apis.BuildEndpoint(baseURL, "/mcp")
	if err != nil {
		fmt.Fprintf(stderr, "warning: invalid MCP URL: %v\n", err)
		return
	}

	if !h.SupportsMCP {
		fmt.Fprintf(stdout, "MCP: %s has no native auto-attach yet. Use server URL: %s\n", h.Label, mcpURL)
		return
	}

	if h.ID != "claude" {
		fmt.Fprintf(stdout, "MCP: manual setup for %s with URL %s\n", h.Label, mcpURL)
		if strings.TrimSpace(vk) != "" {
			fmt.Fprintf(stdout, "MCP: include header \"Authorization: Bearer <your-virtual-key>\" when connecting\n")
		}
		return
	}

	add := []string{"add", "--transport", "http", "bifrost", mcpURL}
	manual := "claude mcp " + strings.Join(add, " ")
	attached := "MCP: attached Claude MCP server 'bifrost'."
	if key := strings.TrimSpace(vk); key != "" {
		payload, err := sonic.Marshal(server{Type: "http", URL: mcpURL, Headers: map[string]string{"Authorization": "Bearer " + key}})
		if err != nil {
			fmt.Fprintln(stderr, "warning: build MCP payload:", err)
			return
		}
		add = []string{"add-json", "bifrost", string(payload)}
		manual = "claude mcp add-json bifrost '<payload>' (with your Authorization header)"
		attached = "MCP: attached Claude MCP server 'bifrost' with virtual key."
	}

	claude := func(args ...string) ([]byte, error) {
		tCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		cmd := exec.CommandContext(tCtx, "claude", append([]string{"mcp"}, args...)...)
		cmd.Dir = dir
		// `get` connects to the server: do not wait for the answer.
		cmd.Env = append(cmd.Environ(), "MCP_TIMEOUT=1")
		return run(cmd)
	}

	if _, err = claude(add...); err != nil {
		// Claude refuses a name that exists, so replace the entry if it is ours.
		if entry, getErr := claude("get", "bifrost"); getErr == nil && isLocal(entry) {
			if !isOurs(entry) {
				fmt.Fprintln(stdout, "MCP: keeping your own 'bifrost' server.")
				return
			}
			if _, err = claude("remove", "-s", "local", "bifrost"); err == nil {
				_, err = claude(add...)
			}
		}
	}
	if err != nil {
		fmt.Fprintf(stderr, "warning: auto MCP add failed. Run: %s\n", manual)
		return
	}
	fmt.Fprintln(stdout, attached)
}

// server is the add-json form of an HTTP MCP server.
type server struct {
	Type    string            `json:"type"`
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers"`
}

// isLocal reports whether `claude mcp get` shows a local scope entry, the one
// that add writes.
func isLocal(entry []byte) bool {
	return strings.Contains(string(entry), "Scope: Local config")
}

// isOurs reports whether the entry that `claude mcp get` shows has the shape
// Bifrost writes: an HTTP server at a /mcp path with no header but Authorization.
func isOurs(entry []byte) bool {
	var isHTTP, atMCP, inHeaders bool
	for line := range strings.Lines(string(entry)) {
		field := strings.TrimSpace(line)
		if inHeaders && strings.HasPrefix(line, "    ") {
			if !strings.HasPrefix(field, "Authorization:") {
				return false
			}
			continue
		}
		inHeaders = field == "Headers:"
		isHTTP = isHTTP || field == "Type: http"
		if address, ok := strings.CutPrefix(field, "URL: "); ok {
			atMCP = strings.HasSuffix(address, "/mcp")
		}
	}
	return isHTTP && atMCP
}
