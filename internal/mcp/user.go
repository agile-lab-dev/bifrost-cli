package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/maximhq/bifrost/cli/internal/harness"
)

// ErrNotOurs reports a user-scope server that Bifrost did not save.
var ErrNotOurs = errors.New("you have your own '" + Name + "' server")

// AddUser saves want as Claude Code's user-scope server in configDir, the value
// of CLAUDE_CONFIG_DIR. A server that is there is replaced only when it is one of
// owned, which Bifrost saved before, and put back when the new one is refused.
func AddUser(ctx context.Context, run Run, configDir string, want Server, owned []Server) error {
	current, err := userEntry(configDir)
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
		if err := removeUser(ctx, run, configDir); err != nil {
			return err
		}
	}
	body, err := json.Marshal(want)
	if err != nil {
		return fmt.Errorf("encode MCP server: %w", err)
	}
	err = addUser(ctx, run, configDir, body)
	if err == nil || current == nil {
		return err
	}
	var old bytes.Buffer
	if json.Compact(&old, current) != nil || addUser(context.WithoutCancel(ctx), run, configDir, old.Bytes()) != nil {
		// The entry is one of Bifrost's: it holds no credential.
		restore := ManualCommand(configDir, "mcp", "add-json", "-s", "user", Name, old.String())
		return fmt.Errorf("%w; the previous server was removed; restore it with: %s", err, restore)
	}
	return err
}

// RemoveUser removes the user-scope server of configDir when it is still the one
// saved, and reports whether it did.
func RemoveUser(ctx context.Context, run Run, configDir string, saved Server) (bool, error) {
	current, err := userEntry(configDir)
	if err != nil || current == nil {
		return false, err
	}
	if !sameServer(current, saved) {
		return false, ErrNotOurs
	}
	err = removeUser(ctx, run, configDir)
	return err == nil, err
}

func addUser(ctx context.Context, run Run, configDir string, server []byte) error {
	if _, err := userCommand(ctx, run, configDir, "add-json", "-s", "user", Name, string(server)); err != nil {
		return fmt.Errorf("claude mcp add-json: %w", err)
	}
	return nil
}

func removeUser(ctx context.Context, run Run, configDir string) error {
	if _, err := userCommand(ctx, run, configDir, "remove", "-s", "user", Name); err != nil {
		return fmt.Errorf("claude mcp remove: %w", err)
	}
	return nil
}

// userCommand runs `claude mcp` on the configuration in configDir.
func userCommand(ctx context.Context, run Run, configDir string, args ...string) ([]byte, error) {
	return command(ctx, func(cmd *exec.Cmd) ([]byte, error) {
		cmd.Env = withoutVariables(cmd.Environ(), "CLAUDE_CONFIG_DIR")
		if configDir != "" {
			cmd.Env = append(cmd.Env, "CLAUDE_CONFIG_DIR="+configDir)
		}
		return run(cmd)
	}, "", append([]string{"mcp"}, args...)...)
}

// sameServer reports whether the saved entry has exactly the fields of server:
// one more, such as a timeout, makes it the user's.
func sameServer(entry json.RawMessage, server Server) bool {
	body, err := json.Marshal(server)
	return err == nil && harness.SameJSON(entry, body)
}

// withoutVariables removes the named variables from env, in any case.
func withoutVariables(env []string, names ...string) []string {
	return slices.DeleteFunc(env, func(entry string) bool {
		variable, _, _ := strings.Cut(entry, "=")
		return slices.ContainsFunc(names, func(name string) bool { return strings.EqualFold(name, variable) })
	})
}

// claudeConfig is the part of Claude Code's .claude.json that holds MCP servers.
type claudeConfig struct {
	Servers  map[string]json.RawMessage `json:"mcpServers"`
	Projects map[string]claudeProject   `json:"projects"`
}

type claudeProject struct {
	Servers map[string]json.RawMessage `json:"mcpServers"`
}

// anyProject reports whether the server of some project matches.
func (c claudeConfig) anyProject(match func(json.RawMessage) bool) bool {
	for _, project := range c.Projects {
		if match(project.Servers[Name]) {
			return true
		}
	}
	return false
}

// readClaudeConfig reads the .claude.json of configDir, or of the home directory
// when it is empty. A missing file holds no server.
func readClaudeConfig(configDir string) (claudeConfig, error) {
	var saved claudeConfig
	if configDir == "" {
		var err error
		if configDir, err = os.UserHomeDir(); err != nil {
			return saved, fmt.Errorf("resolve home dir: %w", err)
		}
	}
	body, err := os.ReadFile(filepath.Join(configDir, ".claude.json"))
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

// userEntry returns the user-scope server of configDir, or nil without one.
func userEntry(configDir string) (json.RawMessage, error) {
	saved, err := readClaudeConfig(configDir)
	return saved.Servers[Name], err
}
