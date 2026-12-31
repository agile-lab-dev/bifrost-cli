package command

import (
	"context"
	"strings"
	"testing"
)

func TestLauncherRefusesABaseURL(t *testing.T) {
	runner, _, _ := newTestRunner(t, nil)

	err := runner.Run(context.Background(), []string{"--base-url", "https://gw.example"})

	if err == nil || !strings.Contains(err.Error(), "does not take --base-url") {
		t.Errorf("Run() = %v", err)
	}
}
