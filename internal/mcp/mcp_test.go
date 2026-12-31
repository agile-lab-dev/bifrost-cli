package mcp

import (
	"context"
	"encoding/json"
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
)

// claude fakes the claude CLI: the subcommands in fails fail.
type claude struct {
	t              *testing.T
	fails          []string
	managed        bool
	dir            string
	calls          []string
	stdout, stderr strings.Builder
}

func (c *claude) run(cmd *exec.Cmd) ([]byte, error) {
	args := cmd.Args[1:]
	c.calls = append(c.calls, strings.Join(args, " "))
	if cmd.Dir != c.dir || cmd.WaitDelay == 0 {
		c.t.Errorf("%v: dir %q, wait delay %s", args, cmd.Dir, cmd.WaitDelay)
	}
	if slices.Contains(c.fails, args[1]) {
		return nil, errors.New("exit status 1")
	}
	return nil, nil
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
	added := attach(context.Background(), &c.stdout, &c.stderr, h, gateway, vk, c.dir,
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

// saved is Claude Code's configuration with a local server for dir's project.
func saved(t *testing.T, dir, server string) string {
	t.Helper()
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	key, err := json.Marshal(filepath.ToSlash(resolved))
	if err != nil {
		t.Fatal(err)
	}
	return `{"projects":{` + string(key) + `:{"mcpServers":{"bifrost":` + server + `}}}}`
}

const keyed = `{"type":"http","url":"https://gw.example/mcp","headers":{"Authorization":"Bearer sk-bf-old"}}`

func TestAttachRemovesASavedKey(t *testing.T) {
	for name, old := range map[string]string{
		"current URL": keyed,
		"old URL":     `{"type":"http","url":"https://old.example/base/mcp?team=1","headers":{"Authorization":"Bearer sk-bf-old"}}`,
	} {
		t.Run(name, func(t *testing.T) {
			c := &claude{t: t, dir: t.TempDir()}
			config(t, saved(t, c.dir, old))
			c.attach("claude", key)
			c.want(removed+session, "", remove)
		})
	}
}

func TestAttachKeepsOtherServers(t *testing.T) {
	with := func(extra string) string { return strings.TrimSuffix(keyed, "}") + "," + extra + "}" }
	header := func(value string) string { return strings.Replace(keyed, "Bearer sk-bf-old", value, 1) }
	for name, other := range map[string]string{
		"another token":  header("Bearer ghp_mine"),
		"variable":       header("Bearer ${BIFROST_KEY}"),
		"another scheme": header("Basic sk-bf-old"),
		"headers helper": with(`"headersHelper":"mine"`),
		"always load":    with(`"alwaysLoad":true`),
		"OAuth":          with(`"oauth":{"clientId":"a"}`),
		"timeout":        with(`"timeout":5000`),
		"SSE":            strings.Replace(keyed, `"http"`, `"sse"`, 1),
		"another path":   strings.Replace(keyed, `/mcp"`, `/tools"`, 1),
		"another header": strings.Replace(keyed, `}}`, `,"x-mine":"1"}}`, 1),
		"no header":      `{"type":"http","url":"https://gw.example/mcp"}`,
		"not a server":   `null`,
	} {
		t.Run(name, func(t *testing.T) {
			c := &claude{t: t, dir: t.TempDir()}
			config(t, saved(t, c.dir, other))
			c.attach("claude", key)
			c.want(session, "")
		})
	}
	t.Run("another project's key", func(t *testing.T) {
		c := &claude{t: t, dir: t.TempDir()}
		config(t, saved(t, t.TempDir(), keyed))
		c.attach("claude", key)
		c.want(session, "")
	})
	t.Run("unreadable configuration", func(t *testing.T) {
		c := &claude{t: t, dir: t.TempDir()}
		config(t, "{")
		c.attach("claude", key)
		c.want(session, "")
	})
}

func TestAttachWarnsWhenTheKeyStays(t *testing.T) {
	c := &claude{t: t, dir: t.TempDir(), fails: []string{"remove"}}
	config(t, saved(t, c.dir, keyed))
	c.attach("claude", key)
	c.want(session, "warning: your key is still saved. Run: claude mcp remove -s local bifrost\n", remove)
}

func TestProjectKeyIsUnknownWhenGitFails(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".git"), []byte("gitdir: missing"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := projectKey(context.Background(), dir); got != "" {
		t.Errorf("projectKey = %q, want none", got)
	}
}

// The keys that Claude Code 2.1.358 gives each kind of checkout.
func TestProjectKey(t *testing.T) {
	root := t.TempDir()
	git := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@t", "-c", "protocol.file.allow=always"}, args...)...)
		cmd.Dir = filepath.Join(root, dir)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	for _, repo := range []string{"lib", "repo", "super"} {
		git(".", "init", "-q", repo)
		git(repo, "commit", "-q", "--allow-empty", "-m", "i")
	}
	git("super", "submodule", "add", "-q", filepath.Join(root, "lib"), "sub")
	git("repo", "worktree", "add", "-q", filepath.Join(root, "linked"), "-b", "a")
	git(".", "init", "-q", "--separate-git-dir="+filepath.Join(root, "gitdir"), "separate")
	git("separate", "commit", "-q", "--allow-empty", "-m", "i")
	git("separate", "worktree", "add", "-q", filepath.Join(root, "separate-linked"), "-b", "b")
	for _, dir := range []string{"plain", "repo/deep"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o700); err != nil {
			t.Fatal(err)
		}
	}

	for dir, want := range map[string]string{
		"plain": "plain", "repo": "repo", "repo/deep": "repo", "linked": "repo",
		"super/sub": "super/sub", "separate": "separate", "separate-linked": "gitdir",
	} {
		got := projectKey(context.Background(), filepath.Join(root, dir))
		gotInfo, gotErr := os.Stat(got)
		wantInfo, wantErr := os.Stat(filepath.Join(root, want))
		if gotErr != nil || wantErr != nil || !os.SameFile(gotInfo, wantInfo) {
			t.Errorf("projectKey(%s) = %q, want %s", dir, got, want)
		}
	}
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

// Claude Code keys a project by its directory, whatever GIT_DIR says.
func TestAttachIgnoresGitRepositoryVariables(t *testing.T) {
	repo := func() string {
		dir := t.TempDir()
		cmd := exec.Command("git", "init", "-q")
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git init: %v: %s", err, out)
		}
		return dir
	}
	current, other := repo(), repo()
	config(t, saved(t, other, keyed))
	t.Setenv("GIT_DIR", filepath.Join(other, ".git"))
	t.Setenv("GIT_WORK_TREE", other)
	c := &claude{t: t, dir: current}
	c.attach("claude", key)
	c.want(session, "")
}

func TestAttachPrintsServerURLWithoutUserInfo(t *testing.T) {
	for _, supportsMCP := range []bool{true, false} {
		c := &claude{t: t}
		attach(context.Background(), &c.stdout, &c.stderr, harness.Harness{ID: "other", Label: "Other", SupportsMCP: supportsMCP},
			"https://canary:canary@gw.example", "", c.dir, host{run: c.run})
		if got := c.stdout.String(); strings.Contains(got, "canary") || !strings.Contains(got, "https://gw.example/mcp") {
			t.Errorf("supports MCP %t: output = %q", supportsMCP, got)
		}
	}
}
