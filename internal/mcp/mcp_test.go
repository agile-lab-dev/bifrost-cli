package mcp

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/maximhq/bifrost/cli/internal/harness"
)

const (
	gateway = "https://gw.example"
	key     = "sk-bf-new"
	stored  = `{"projects":{"/p":{"mcpServers":{"bifrost":{"type":"http","url":"https://gw.example/mcp","headers":{"Authorization":"Bearer sk-bf-old"}}}}}}`
)

// entry is what `claude mcp get bifrost` prints for a server.
func entry(scope, kind, url string, headers ...string) string {
	out := "bifrost:\n  Scope: " + scope + " config (private to you in this project)\n" +
		"  Status: ✘ Failed to connect\n  Issue: connection timed out after 1ms\n" +
		"  Type: " + kind + "\n  URL: " + url + "\n"
	if len(headers) > 0 {
		out += "  Headers:\n"
		for _, header := range headers {
			out += "    " + header + ": [REDACTED]\n"
		}
	}
	return out + "\nTo remove this server, run: claude mcp remove bifrost -s local\n"
}

// claude fakes the claude CLI: get prints entry and the subcommands in fails fail.
type claude struct {
	t              *testing.T
	entry          string
	fails          []string
	managed        bool
	calls          []string
	stdout, stderr strings.Builder
}

func (c *claude) run(cmd *exec.Cmd) ([]byte, error) {
	args := cmd.Args[1:]
	if len(args) > 2 && args[0] == "--settings" {
		if args[1] != `{"env":{"MCP_TIMEOUT":"1"}}` {
			c.t.Errorf("settings = %q: get would wait for the server", args[1])
		}
		args = args[2:]
	}
	c.calls = append(c.calls, strings.Join(args, " "))
	if cmd.Dir != "/project" || cmd.WaitDelay == 0 {
		c.t.Errorf("%v: dir %q, wait delay %s", args, cmd.Dir, cmd.WaitDelay)
	}
	if slices.Contains(c.fails, args[1]) {
		return nil, errors.New("exit status 1")
	}
	return []byte(c.entry), nil
}

// config writes Claude Code's own configuration file.
func config(t *testing.T, body string) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", dir)
	if body != "" {
		if err := os.WriteFile(filepath.Join(dir, ".claude.json"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func (c *claude) attach(agent, vk string) bool {
	h, ok := harness.Get(agent)
	if !ok {
		c.t.Fatalf("no %s harness", agent)
	}
	added := attach(context.Background(), &c.stdout, &c.stderr, h, gateway, vk, "/project",
		host{run: c.run, managed: func() bool { return c.managed }})
	if strings.Contains(c.stdout.String()+c.stderr.String(), key) {
		c.t.Errorf("output shows the virtual key: %s%s", &c.stdout, &c.stderr)
	}
	return added
}

func (c *claude) want(stdout, stderr string, calls ...string) {
	c.t.Helper()
	if !slices.Equal(c.calls, calls) {
		c.t.Errorf("claude ran %q, want %q", c.calls, calls)
	}
	if c.stdout.String() != stdout || c.stderr.String() != stderr {
		c.t.Errorf("output = %q %q, want %q %q", &c.stdout, &c.stderr, stdout, stderr)
	}
}

const (
	get     = "mcp get bifrost"
	remove  = "mcp remove -s local bifrost"
	session = "MCP: this session has the gateway's MCP server 'bifrost'.\n"
	removed = "MCP: removed the 'bifrost' server that saved your key for this project.\n"
)

func TestAttachSavesNothing(t *testing.T) {
	for name, body := range map[string]string{
		"no configuration": "",
		"no saved key":     `{"projects":{"/p":{"mcpServers":{"bifrost":{"type":"http","url":"https://gw.example/mcp"}}}}}`,
		"the user's own":   `{"projects":{"/p":{"mcpServers":{"bifrost":{"type":"http","url":"https://gw.example/mcp","headers":{"Authorization":"a","x-mine":"b"}}}}}}`,
	} {
		t.Run(name, func(t *testing.T) {
			config(t, body)
			c := &claude{t: t}
			if !c.attach("claude", key) {
				t.Error("the session got no MCP server")
			}
			c.want(session, "")
		})
	}
}

func TestAttachRemovesASavedKey(t *testing.T) {
	for name, old := range map[string]string{
		"current URL":      entry("Local", "http", gateway+"/mcp", "Authorization"),
		"old URL":          entry("Local", "http", "https://old.example/base/mcp?team=1", "Authorization"),
		"Windows newlines": strings.ReplaceAll(entry("Local", "http", gateway+"/mcp", "Authorization"), "\n", "\r\n"),
	} {
		t.Run(name, func(t *testing.T) {
			config(t, stored)
			c := &claude{t: t, entry: old}
			c.attach("claude", key)
			c.want(removed+session, "", get, remove)
		})
	}
}

func TestAttachKeepsOtherServers(t *testing.T) {
	ours := entry("Local", "http", gateway+"/mcp", "Authorization")
	for name, other := range map[string]string{
		"none":           "",
		"user scope":     entry("User", "http", gateway+"/mcp", "Authorization"),
		"SSE":            entry("Local", "sse", gateway+"/mcp", "Authorization"),
		"another path":   entry("Local", "http", gateway+"/tools", "Authorization"),
		"another header": entry("Local", "http", gateway+"/mcp", "Authorization", "x-mine"),
		"no header":      entry("Local", "http", gateway+"/mcp"),
		"OAuth":          strings.Replace(ours, "\nTo remove", "  OAuth: client_id configured\n\nTo remove", 1),
		"timeout":        strings.Replace(ours, "\nTo remove", "  Timeout: 5000ms\n\nTo remove", 1),
	} {
		t.Run(name, func(t *testing.T) {
			config(t, stored)
			c := &claude{t: t, entry: other}
			c.attach("claude", key)
			c.want(session, "", get)
		})
	}
}

func TestAttachWarnsWhenTheKeyStays(t *testing.T) {
	config(t, stored)
	c := &claude{t: t, entry: entry("Local", "http", gateway+"/mcp", "Authorization"), fails: []string{"remove"}}
	c.attach("claude", key)
	c.want(session, "warning: your key is still saved. Run: claude mcp remove -s local bifrost\n", get, remove)
}

func TestAttachLeavesManagedServersAlone(t *testing.T) {
	config(t, "")
	c := &claude{t: t, managed: true}
	if c.attach("claude", key) {
		t.Error("claude would not start with --mcp-config")
	}
	c.want("MCP: managed-mcp.json controls Claude Code's MCP servers; not adding 'bifrost'.\n", "")
}

func TestAttachOnlyPrintsForOtherAgents(t *testing.T) {
	c := &claude{t: t}
	if c.attach("codex", key) || len(c.calls) > 0 || !strings.Contains(c.stdout.String(), gateway+"/mcp") {
		t.Errorf("codex: calls %q, output %q", c.calls, &c.stdout)
	}
}
