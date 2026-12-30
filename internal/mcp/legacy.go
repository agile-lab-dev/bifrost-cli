package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"strings"
)

// removeSavedKey removes the server that an earlier version saved for dir's
// project with the virtual key in it.
func removeSavedKey(ctx context.Context, stdout, stderr io.Writer, run Run, dir string) {
	if !savesKey() {
		return
	}
	entry, err := getEntry(ctx, run, dir)
	if err != nil || !holdsSavedKey(string(entry)) {
		return
	}
	if _, err := command(ctx, run, dir, "mcp", "remove", "-s", "local", Name); err != nil {
		fmt.Fprintf(stderr, "warning: your key is still saved. Run: claude mcp remove -s local %s\n", Name)
		return
	}
	fmt.Fprintf(stdout, "MCP: removed the '%s' server that saved your key for this project.\n", Name)
}

// savesKey reports whether any project may still have a server with a key, so
// that a launch asks claude only then.
func savesKey() bool {
	saved, err := readClaudeConfig()
	if err != nil {
		return true
	}
	for _, project := range saved.Projects {
		if keyedEntry(project.Servers[Name]) {
			return true
		}
	}
	return false
}

// keyedEntry reports whether a saved entry has the shape of one that an earlier
// version saved with a key.
func keyedEntry(entry json.RawMessage) bool {
	var saved struct {
		Type    string            `json:"type"`
		URL     string            `json:"url"`
		Headers map[string]string `json:"headers"`
	}
	decoder := json.NewDecoder(bytes.NewReader(entry))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&saved) != nil {
		return false
	}
	_, hasKey := saved.Headers["Authorization"]
	return hasKey && len(saved.Headers) == 1 && saved.Type == "http" && atMCPPath(saved.URL)
}

func atMCPPath(address string) bool {
	parsed, err := url.Parse(address)
	return err == nil && strings.HasSuffix(parsed.Path, "/mcp")
}

// getEntry is `claude mcp get`, which finds the project of dir as Claude Code
// does. It also connects to the server: --settings cuts the wait, because the
// user's settings outrank the environment.
func getEntry(ctx context.Context, run Run, dir string) ([]byte, error) {
	return command(ctx, run, dir, "--settings", `{"env":{"MCP_TIMEOUT":"1"}}`, "mcp", "get", Name)
}

// holdsSavedKey reports whether the entry that `claude mcp get` shows is what an
// earlier version saved with a key: a local HTTP server at a /mcp path whose
// only header is Authorization, with no other setting that get prints.
func holdsSavedKey(entry string) bool {
	var isLocal, isHTTP, atMCP, inHeaders, hasKey bool
	for line := range strings.Lines(entry) {
		field := strings.TrimSpace(line)
		if inHeaders && strings.HasPrefix(line, "    ") {
			if !strings.HasPrefix(field, "Authorization:") {
				return false
			}
			hasKey = true
			continue
		}
		inHeaders = field == "Headers:"
		if strings.HasPrefix(field, "OAuth:") || strings.HasPrefix(field, "Timeout:") {
			return false
		}
		isLocal = isLocal || strings.HasPrefix(field, "Scope: Local config")
		isHTTP = isHTTP || field == "Type: http"
		if address, ok := strings.CutPrefix(field, "URL: "); ok {
			atMCP = atMCPPath(address)
		}
	}
	return isLocal && isHTTP && atMCP && hasKey
}
