package runtime

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/maximhq/bifrost/cli/internal/harness"
	"github.com/maximhq/bifrost/cli/internal/testenv"
)

func TestPiLaunchPassesACommandInsteadOfACredential(t *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	printArgs := []string{"auth", "print-token", "--allow-virtual-key"}
	for name, test := range map[string]struct {
		spec LaunchSpec
		want []string
	}{
		"session":       {LaunchSpec{Context: "work", AgentToken: "ck-bf-agent-secret"}, append([]string{executable, "--context=work", "--base-url=https://gateway.example"}, printArgs...)},
		"ad hoc":        {LaunchSpec{VirtualKey: "sk-bf-secret"}, append([]string{executable, "--context=", "--base-url=https://gateway.example"}, printArgs...)},
		"no credential": {LaunchSpec{Context: "work"}, []string{}},
	} {
		t.Run(name, func(t *testing.T) {
			testenv.SetHome(t, t.TempDir())
			t.Setenv("PI_CODING_AGENT_DIR", filepath.Join(t.TempDir(), "agent"))
			t.Setenv("OPENAI_API_KEY", "from-shell")
			spec := test.spec
			spec.Harness, _ = harness.Get("pi")
			spec.BaseURL, spec.Model = "https://gateway.example", "p/m"
			prepared, err := PrepareCommand(context.Background(), spec)
			if err != nil {
				t.Fatal(err)
			}
			defer prepared.Cleanup()
			var command []string
			if err := json.Unmarshal([]byte(environmentValue(prepared.Cmd.Env, "BIFROST_PI_AUTH_COMMAND")), &command); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(command, test.want) {
				t.Fatalf("command = %q, want %q", command, test.want)
			}
			if got := environmentValue(prepared.Cmd.Env, "OPENAI_API_KEY"); got != "" {
				t.Fatalf("OPENAI_API_KEY = %q", got)
			}
			// The extension ignores the command under another agent directory.
			if got, want := environmentValue(prepared.Cmd.Env, "BIFROST_PI_AUTH_DIR"), environmentValue(prepared.Cmd.Env, "PI_CODING_AGENT_DIR"); got != want {
				t.Fatalf("BIFROST_PI_AUTH_DIR = %q, want %q", got, want)
			}
			extension := filepath.Join(environmentValue(prepared.Cmd.Env, "PI_CODING_AGENT_DIR"), harness.PiExtensionName)
			if got := argumentValue(prepared.Cmd.Args, "-e"); got != extension {
				t.Fatalf("-e %q, want %q", got, extension)
			}
		})
	}
}
