package command

import (
	"context"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/maximhq/bifrost/cli/internal/testenv"
)

var removedAgentNames = []string{"antigravity", "agui", "agy", "anti-gravity"}

func TestRemovedAgentNamesAreUnknown(t *testing.T) {
	const unconfigurable = "does not support persistent Bifrost configuration"
	for _, name := range removedAgentNames {
		for _, test := range []struct {
			args []string
			want string
		}{
			{[]string{name}, "unknown command"},
			{[]string{"run", name}, "unknown coding agent"},
			{[]string{"configure", name}, unconfigurable},
			{[]string{"unconfigure", name}, unconfigurable},
		} {
			t.Run(strings.Join(test.args, " "), func(t *testing.T) {
				home := t.TempDir()
				testenv.SetHome(t, home)
				runner, _, _ := newTestRunner(t, nil)
				err := runner.Run(context.Background(), test.args)
				if err == nil || !strings.Contains(err.Error(), test.want) {
					t.Fatalf("error = %v, want %q", err, test.want)
				}
				if entries, err := os.ReadDir(home); err != nil || len(entries) != 0 {
					t.Errorf("wrote %v (%v)", entries, err)
				}
			})
		}
	}
}

func TestHelpAndCompletionOmitRemovedAgents(t *testing.T) {
	removed := regexp.MustCompile(`(?i)\b(` + strings.Join(removedAgentNames, "|") + `)\b`)
	for _, args := range [][]string{{"help"}, {"completion", "bash"}, {"completion", "zsh"}, {"completion", "fish"}} {
		runner, out, _ := newTestRunner(t, nil)
		if err := runner.Run(context.Background(), args); err != nil {
			t.Fatal(err)
		}
		if found := removed.FindAllString(out.String(), -1); found != nil {
			t.Errorf("%v names %v", args, found)
		}
	}
}
