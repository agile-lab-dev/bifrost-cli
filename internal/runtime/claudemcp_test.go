package runtime

import (
	"os"
	"slices"
	"strings"
	"testing"
)

// mcpFile returns the content of the launch's --mcp-config file, or "".
func mcpFile(t *testing.T, args []string) string {
	t.Helper()
	for _, arg := range args {
		if path, ok := strings.CutPrefix(arg, "--mcp-config="); ok {
			body, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			return string(body)
		}
	}
	return ""
}

func TestClaudeLaunchPassesTheMCPServer(t *testing.T) {
	t.Run("with a credential", func(t *testing.T) {
		args, _ := launchClaude(t, t.TempDir(), LaunchSpec{MCP: true, VirtualKey: "sk-bf-launch", Context: "work"})
		body := mcpFile(t, args)
		for _, want := range []string{`"url":"https://launch.example/mcp"`, `"headersHelper":`, "--format=headers", "--context=work"} {
			if !strings.Contains(body, want) {
				t.Errorf("MCP config %s has no %s", body, want)
			}
		}
		if strings.Contains(body+strings.Join(args, " "), "sk-bf-launch") {
			t.Error("the key is in the MCP config or the arguments")
		}
	})
	t.Run("without a credential", func(t *testing.T) {
		args, _ := launchClaude(t, t.TempDir(), LaunchSpec{MCP: true})
		want := `{"mcpServers":{"bifrost":{"type":"http","url":"https://launch.example/mcp"}}}`
		if body := mcpFile(t, args); body != want {
			t.Errorf("MCP config = %s, want %s", body, want)
		}
	})
	t.Run("not asked", func(t *testing.T) {
		args, _ := launchClaude(t, t.TempDir(), LaunchSpec{VirtualKey: "sk-bf-launch"})
		if slices.ContainsFunc(args, func(arg string) bool { return strings.HasPrefix(arg, "--mcp-config") }) {
			t.Errorf("arguments = %q", args)
		}
	})
}
