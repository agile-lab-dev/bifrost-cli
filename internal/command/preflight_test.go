package command

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestRunRejectedByGatewayNamesBothWaysToAuthenticate(t *testing.T) {
	bin := t.TempDir()
	name := "codex"
	if runtime.GOOS == "windows" {
		name += ".bat"
	}
	if err := os.WriteFile(filepath.Join(bin, name), []byte("exit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	for _, key := range []string{"", "sk-bf-wrong"} {
		runner, _, store := newTestRunner(t, testRoundTripFunc(func(request *http.Request) (*http.Response, error) {
			response := jsonResponse(request, `{}`)
			response.StatusCode = http.StatusUnauthorized
			return response, nil
		}))
		store["test:virtual-key"] = key

		err := runner.Run(context.Background(), []string{"run", "codex"})

		if err == nil {
			t.Fatalf("key %q: Run() = nil, want a rejection", key)
		}
		for _, want := range []string{"bifrost auth login", "bifrost auth set-virtual-key --stdin"} {
			if strings.Count(err.Error(), want) != 1 {
				t.Errorf("key %q: error %q, want %q once", key, err, want)
			}
		}
	}
}
