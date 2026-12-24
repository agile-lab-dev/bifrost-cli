package runtime

import (
	"context"
	"slices"
	"testing"

	"github.com/maximhq/bifrost/cli/internal/harness"
)

func TestPrepareCommandAppliesClaudeModels(t *testing.T) {
	roles := map[string]string{"haiku": "p/haiku", "subagent": "p/sub"}
	for _, agent := range []string{"claude", "gemini"} {
		h, _ := harness.Get(agent)
		prepared, err := PrepareCommand(context.Background(), LaunchSpec{Harness: h, BaseURL: "https://gateway.example", Model: "p/main", ClaudeModels: roles})
		if err != nil {
			t.Fatal(err)
		}
		defer prepared.Cleanup()
		for _, want := range []string{"ANTHROPIC_DEFAULT_HAIKU_MODEL=p/haiku", "ANTHROPIC_DEFAULT_OPUS_MODEL=p/main", "ANTHROPIC_DEFAULT_FABLE_MODEL=p/main", "CLAUDE_CODE_SUBAGENT_MODEL=p/sub"} {
			if got := slices.Contains(prepared.Cmd.Env, want); got != (agent == "claude") {
				t.Errorf("%s: %s present = %v", agent, want, got)
			}
		}
	}
	claude, _ := harness.Get("claude")
	if _, err := PrepareCommand(context.Background(), LaunchSpec{Harness: claude, BaseURL: "https://gateway.example", Model: "opusplan"}); err == nil {
		t.Fatal("expected opusplan without slots to fail")
	}
}

func TestPrepareCommandDropsEnclosingLaunchModels(t *testing.T) {
	t.Setenv("CLAUDE_CODE_SUBAGENT_MODEL", "a/sub")
	t.Setenv("CLAUDE_CODE_AUTO_MODE_MODEL", "mine")
	t.Setenv(claudeRoleEnv, "CLAUDE_CODE_SUBAGENT_MODEL")
	claude, _ := harness.Get("claude")
	prepared, err := PrepareCommand(context.Background(), LaunchSpec{Harness: claude, BaseURL: "https://gateway.example"})
	if err != nil {
		t.Fatal(err)
	}
	defer prepared.Cleanup()
	if slices.Contains(prepared.Cmd.Env, "CLAUDE_CODE_SUBAGENT_MODEL=a/sub") || !slices.Contains(prepared.Cmd.Env, "CLAUDE_CODE_AUTO_MODE_MODEL=mine") {
		t.Fatalf("env = %v", prepared.Cmd.Env)
	}
}
