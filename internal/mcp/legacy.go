package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// removeSavedKey removes the server that an earlier version saved for dir's
// project with the virtual key in it. When in doubt, it removes nothing.
func removeSavedKey(ctx context.Context, stdout, stderr io.Writer, run Run, dir string) {
	// Git is asked for the project only when some project holds a key.
	saved, err := readClaudeConfig(os.Getenv("CLAUDE_CONFIG_DIR"))
	if err != nil || !saved.anyProject(holdsSavedKey) {
		return
	}
	if !holdsSavedKey(saved.Projects[projectKey(ctx, dir)].Servers[Name]) {
		return
	}
	if _, err := command(ctx, run, dir, "mcp", "remove", "-s", "local", Name); err != nil {
		fmt.Fprintf(stderr, "warning: your key is still saved. Run: claude mcp remove -s local %s\n", Name)
		return
	}
	fmt.Fprintf(stdout, "MCP: removed the '%s' server that saved your key for this project.\n", Name)
}

// holdsSavedKey reports whether a saved entry is exactly what an earlier version
// saved with a virtual key: an HTTP server at a /mcp path whose only header is
// that key, and no other field.
func holdsSavedKey(entry json.RawMessage) bool {
	var saved struct {
		Type    string            `json:"type"`
		URL     string            `json:"url"`
		Headers map[string]string `json:"headers"`
	}
	decoder := json.NewDecoder(bytes.NewReader(entry))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&saved) != nil || saved.Type != "http" || len(saved.Headers) != 1 {
		return false
	}
	address, err := url.Parse(saved.URL)
	return err == nil && strings.HasSuffix(address.Path, "/mcp") &&
		strings.HasPrefix(saved.Headers["Authorization"], "Bearer sk-bf-")
}

// gitRepositoryVariables tell git which repository to use.
var gitRepositoryVariables = []string{
	"GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_INDEX_FILE", "GIT_OBJECT_DIRECTORY", "GIT_NAMESPACE",
	"GIT_CEILING_DIRECTORIES", "GIT_DISCOVERY_ACROSS_FILESYSTEM",
}

// projectKey is the key of dir's project in .claude.json, as Claude Code 2.1.358
// gives it: the main checkout for a worktree, the checkout itself for a submodule
// or a separate git directory, and dir outside git. It is "" when unsure.
func projectKey(ctx context.Context, dir string) string {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "rev-parse", "--path-format=absolute", "--git-dir", "--git-common-dir", "--show-toplevel")
	cmd.Dir = dir
	// Claude Code goes by the directory alone. These would name another
	// repository, and the removal would hit the wrong project.
	cmd.Env = withoutVariables(cmd.Environ(), gitRepositoryVariables...)
	output, err := cmd.Output()
	lines := strings.Split(strings.TrimSpace(strings.ReplaceAll(string(output), "\r", "")), "\n")
	if err != nil || len(lines) != 3 {
		// A checkout that git cannot read has a key that cannot be known.
		if inCheckout(dir) {
			return ""
		}
		if absolute, err := filepath.Abs(dir); err == nil {
			dir = absolute
		}
		if resolved, err := filepath.EvalSymlinks(dir); err == nil {
			dir = resolved
		}
		return filepath.ToSlash(dir)
	}
	gitDir, commonDir, checkout := lines[0], lines[1], lines[2]
	switch {
	case gitDir == commonDir:
		return checkout
	case filepath.Base(commonDir) == ".git":
		return filepath.ToSlash(filepath.Dir(commonDir))
	default:
		return commonDir
	}
}

// inCheckout reports whether dir or a parent of it holds .git.
func inCheckout(dir string) bool {
	dir, err := filepath.Abs(dir)
	for err == nil {
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			return true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return false
		}
		dir = parent
	}
	return true
}
