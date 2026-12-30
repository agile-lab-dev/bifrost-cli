package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/maximhq/bifrost/cli/internal/harness"
)

// ErrNotOurs reports a user-scope server that Bifrost did not save.
var ErrNotOurs = errors.New("you have your own '" + Name + "' server")

// AddUser saves want as Claude Code's user-scope server. A server that is there
// is replaced only when it is one of owned, which Bifrost saved before.
func AddUser(ctx context.Context, run Run, want Server, owned []Server) error {
	current, err := userEntry()
	if err != nil {
		return err
	}
	if current != nil {
		if sameServer(current, want) {
			return nil
		}
		if !slices.ContainsFunc(owned, func(server Server) bool { return sameServer(current, server) }) {
			return ErrNotOurs
		}
		if err := removeUser(ctx, run); err != nil {
			return err
		}
	}
	body, err := json.Marshal(want)
	if err != nil {
		return fmt.Errorf("encode MCP server: %w", err)
	}
	if _, err := command(ctx, run, "", "mcp", "add-json", "-s", "user", Name, string(body)); err != nil {
		return fmt.Errorf("claude mcp add-json: %w", err)
	}
	return nil
}

// RemoveUser removes the user-scope server when it is still the one saved.
func RemoveUser(ctx context.Context, run Run, saved Server) error {
	current, err := userEntry()
	if err != nil || current == nil {
		return err
	}
	if !sameServer(current, saved) {
		return ErrNotOurs
	}
	return removeUser(ctx, run)
}

func removeUser(ctx context.Context, run Run) error {
	if _, err := command(ctx, run, "", "mcp", "remove", "-s", "user", Name); err != nil {
		return fmt.Errorf("claude mcp remove: %w", err)
	}
	return nil
}

// sameServer reports whether the saved entry has exactly the fields of server:
// one more, such as a timeout, makes it the user's.
func sameServer(entry json.RawMessage, server Server) bool {
	body, err := json.Marshal(server)
	return err == nil && harness.SameJSON(entry, body)
}

// claudeConfig is the part of Claude Code's .claude.json that holds MCP servers.
type claudeConfig struct {
	Servers  map[string]json.RawMessage `json:"mcpServers"`
	Projects map[string]struct {
		Servers map[string]json.RawMessage `json:"mcpServers"`
	} `json:"projects"`
}

// readClaudeConfig reads .claude.json, which `claude mcp` writes. A missing file
// holds no server.
func readClaudeConfig() (claudeConfig, error) {
	var saved claudeConfig
	dir := os.Getenv("CLAUDE_CONFIG_DIR")
	if dir == "" {
		var err error
		if dir, err = os.UserHomeDir(); err != nil {
			return saved, fmt.Errorf("resolve home dir: %w", err)
		}
	}
	body, err := os.ReadFile(filepath.Join(dir, ".claude.json"))
	if errors.Is(err, os.ErrNotExist) {
		return saved, nil
	}
	if err != nil {
		return saved, fmt.Errorf("read Claude configuration: %w", err)
	}
	if err := json.Unmarshal(body, &saved); err != nil {
		return saved, fmt.Errorf("parse Claude configuration: %w", err)
	}
	return saved, nil
}

// userEntry returns the user-scope server, or nil without one.
func userEntry() (json.RawMessage, error) {
	saved, err := readClaudeConfig()
	return saved.Servers[Name], err
}
