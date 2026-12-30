package runtime

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/maximhq/bifrost/cli/internal/mcp"
	"github.com/maximhq/bifrost/cli/internal/testenv"
)

// mcpFile returns the content of the launch's --mcp-config file, or "".
func mcpFile(t *testing.T, args []string) string {
	t.Helper()
	path, found := flagValue(args, "--mcp-config")
	if !found {
		return ""
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func TestClaudeLaunchPassesTheMCPServer(t *testing.T) {
	t.Run("with a credential", func(t *testing.T) {
		args, _ := launchClaude(t, t.TempDir(), LaunchSpec{MCP: true, VirtualKey: "sk-bf-launch", Context: "work"})
		body := mcpFile(t, args)
		var config struct {
			Servers map[string]mcp.Server `json:"mcpServers"`
		}
		if err := json.Unmarshal([]byte(body), &config); err != nil {
			t.Fatal(err)
		}
		server := config.Servers["bifrost"]
		if server.URL != "https://launch.example/mcp" {
			t.Errorf("url = %q", server.URL)
		}
		helper := testenv.Script(t, server.HeadersHelper)
		for _, want := range []string{"--format=headers", "--context=work"} {
			if !strings.Contains(helper, want) {
				t.Errorf("headersHelper %q has no %s", helper, want)
			}
		}
		// The decoded helper too: an encoded one would hide the key.
		if strings.Contains(body+helper+strings.Join(args, " "), "sk-bf-launch") {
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
		if _, found := flagValue(args, "--mcp-config"); found {
			t.Errorf("arguments = %q", args)
		}
	})
}
