package mcp

import (
	"context"
	"errors"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/maximhq/bifrost/cli/internal/harness"
)

const (
	gateway = "https://gw.example"
	key     = "sk-bf-new"
	kept    = "MCP: keeping your own 'bifrost' server.\n"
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

// claude fakes the claude CLI: it has the entry that get prints, and fails the
// subcommands named in fails. Adding over an entry fails until it is removed.
type claude struct {
	t      *testing.T
	entry  string
	fails  []string
	calls  []string
	stdout strings.Builder
	stderr strings.Builder
}

func (c *claude) run(cmd *exec.Cmd) ([]byte, error) {
	verb := cmd.Args[2]
	c.calls = append(c.calls, strings.Join(cmd.Args[1:], " "))
	if cmd.Dir != "/project" {
		c.t.Errorf("%s ran in %q, want /project", verb, cmd.Dir)
	}
	if verb == "get" && !slices.Contains(cmd.Env, "MCP_TIMEOUT=1") {
		c.t.Error("get waits for the server to answer: no MCP_TIMEOUT=1")
	}
	exists := strings.HasPrefix(verb, "add") && strings.Contains(c.entry, "Scope: Local")
	if exists || slices.Contains(c.fails, verb) {
		return nil, errors.New("exit status 1")
	}
	if verb == "remove" {
		c.entry = ""
	}
	return []byte(c.entry), nil
}

func (c *claude) attach(vk string) {
	h, ok := harness.Get("claude")
	if !ok {
		c.t.Fatal("no claude harness")
	}
	attach(context.Background(), &c.stdout, &c.stderr, h, gateway, vk, "/project", c.run)
	if strings.Contains(c.stdout.String()+c.stderr.String(), key) {
		c.t.Errorf("output shows the virtual key: %s%s", &c.stdout, &c.stderr)
	}
}

func (c *claude) wantCalls(want ...string) {
	c.t.Helper()
	if !slices.Equal(c.calls, want) {
		c.t.Errorf("claude ran %q, want %q", c.calls, want)
	}
}

const (
	addWithKey = `mcp add-json bifrost {"type":"http","url":"https://gw.example/mcp","headers":{"Authorization":"Bearer sk-bf-new"}}`
	addNoKey   = "mcp add --transport http bifrost https://gw.example/mcp"
	get        = "mcp get bifrost"
	remove     = "mcp remove -s local bifrost"
)

func TestAttachAddsAMissingServerOnce(t *testing.T) {
	c := &claude{t: t}
	c.attach(key)
	c.wantCalls(addWithKey)
}

func TestAttachReplacesItsOwnServer(t *testing.T) {
	for name, old := range map[string]string{
		"old key":          entry("Local", "http", gateway+"/mcp", "Authorization"),
		"old URL":          entry("Local", "http", "https://old.example/base/mcp", "Authorization"),
		"no key before":    entry("Local", "http", "https://old.example/mcp"),
		"Windows newlines": strings.ReplaceAll(entry("Local", "http", gateway+"/mcp", "Authorization"), "\n", "\r\n"),
	} {
		t.Run(name, func(t *testing.T) {
			c := &claude{t: t, entry: old}
			c.attach(key)
			c.wantCalls(addWithKey, get, remove, addWithKey)
			if want := "MCP: attached Claude MCP server 'bifrost' with virtual key.\n"; c.stdout.String() != want || c.stderr.Len() > 0 {
				t.Errorf("output = %q %q, want %q", &c.stdout, &c.stderr, want)
			}
		})
	}
}

func TestAttachWithoutAKeyDropsTheOldOne(t *testing.T) {
	c := &claude{t: t, entry: entry("Local", "http", gateway+"/mcp", "Authorization")}
	c.attach("")
	c.wantCalls(addNoKey, get, remove, addNoKey)
}

func TestAttachKeepsTheUsersServer(t *testing.T) {
	for name, own := range map[string]string{
		"stdio":          "bifrost:\n  Scope: Local config (private to you in this project)\n  Type: stdio\n  Command: /usr/bin/true\n",
		"SSE":            entry("Local", "sse", gateway+"/mcp"),
		"another path":   entry("Local", "http", gateway+"/tools"),
		"another header": entry("Local", "http", gateway+"/mcp", "Authorization", "x-bf-mcp-include-tools"),
	} {
		t.Run(name, func(t *testing.T) {
			c := &claude{t: t, entry: own}
			c.attach("")
			c.wantCalls(addNoKey, get)
			if c.stdout.String() != kept || c.stderr.Len() > 0 {
				t.Errorf("output = %q %q, want %q", &c.stdout, &c.stderr, kept)
			}
		})
	}
}

func TestAttachWarnsAndChangesNothingElse(t *testing.T) {
	own := entry("Local", "http", gateway+"/mcp")
	for name, test := range map[string]struct {
		entry string
		fails []string
		calls []string
	}{
		"add fails, no server":        {"", []string{"add"}, []string{addNoKey, get}},
		"add fails, another scope":    {entry("User", "http", gateway+"/mcp"), []string{"add"}, []string{addNoKey, get}},
		"get fails":                   {own, []string{"get"}, []string{addNoKey, get}},
		"remove fails":                {own, []string{"remove"}, []string{addNoKey, get, remove}},
		"add fails after the removal": {own, []string{"add"}, []string{addNoKey, get, remove, addNoKey}},
	} {
		t.Run(name, func(t *testing.T) {
			c := &claude{t: t, entry: test.entry, fails: test.fails}
			c.attach("")
			c.wantCalls(test.calls...)
			want := "warning: auto MCP add failed. Run: claude mcp add --transport http bifrost " + gateway + "/mcp\n"
			if c.stderr.String() != want || c.stdout.Len() > 0 {
				t.Errorf("output = %q %q, want %q", &c.stdout, &c.stderr, want)
			}
		})
	}
}
