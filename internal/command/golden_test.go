package command

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

var updateGolden = flag.Bool("update", false, "rewrite the golden files")

// TestGoldenOutput pins help, completion and usage errors, which users and
// scripts read. After an intended change, run:
//
//	go test ./internal/command -run Golden -update
func TestGoldenOutput(t *testing.T) {
	var commandHelp []string
	for _, name := range slices.Sorted(maps.Keys(commandSpecs)) {
		commandHelp = append(commandHelp, name+" --help")
	}
	commandHelp = append(commandHelp,
		"context --help", "context add --help", "context set-model --help", "resources --help",
		"launch --help", "claude --help", "virtual-keys --help", "models --help",
	)
	for name, invocations := range map[string][]string{
		"help":            {"help"},
		"command-help":    commandHelp,
		"completion-bash": {"completion bash"},
		"completion-zsh":  {"completion zsh"},
		"completion-fish": {"completion fish"},
		"usage-errors": {
			"nonsense", "--timeout", "--timeout never help", "--output xml context list",
			"completion", "completion powershell",
			"context nonsense", "context add", "context use", "context delete test", "context set-model nonsense x",
			"config nonsense", "auth nonsense", "status extra", "doctor extra", "usage nonsense",
			"request GET", "http nonsense", "api nonsense", "api call nonsense",
			"chat test/model", "infer nonsense", "infer embeddings", "run nonsense",
			"configure nonsense", "unconfigure nonsense", "resources nonsense",
			"models nonsense", "teams get", "teams delete t1", "models list --nonsense",
		},
	} {
		t.Run(name, func(t *testing.T) {
			var transcript strings.Builder
			for _, invocation := range invocations {
				transcript.WriteString(runTranscript(t, strings.Fields(invocation)))
			}
			path := filepath.Join("testdata", name+".golden")
			if *updateGolden {
				if err := os.MkdirAll("testdata", 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(transcript.String()), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			got, expected := strings.Split(transcript.String(), "\n"), strings.Split(string(want), "\n")
			for line := range max(len(got), len(expected)) {
				if line >= len(got) || line >= len(expected) || got[line] != expected[line] {
					t.Fatalf("%s differs from line %d; rerun with -update if the change is intended\ngot:\n%s", path, line+1, transcript.String())
				}
			}
		})
	}
}

// runTranscript runs one invocation and returns what a user would see of it.
func runTranscript(t *testing.T, args []string) string {
	t.Helper()
	runner, stdout, _ := newTestRunner(t, testRoundTripFunc(func(request *http.Request) (*http.Response, error) {
		t.Errorf("%q called the gateway: %s", args, request.URL)
		return nil, fmt.Errorf("no gateway in this test")
	}))
	stderr := &bytes.Buffer{}
	runner.ErrOut = stderr
	err := runner.Run(context.Background(), args)
	if err != nil {
		fmt.Fprintf(stderr, "bifrost: %v\n", err)
	}
	transcript := "$ bifrost " + strings.Join(args, " ") + "\n" + stdout.String()
	if stderr.Len() > 0 {
		transcript += "[stderr]\n" + stderr.String()
	}
	if code := ExitCode(err); code != ExitSuccess {
		transcript += fmt.Sprintf("[exit %d]\n", code)
	}
	return transcript
}
