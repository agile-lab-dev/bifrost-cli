package command

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/maximhq/bifrost/cli/internal/testenv"
)

const pricedModels = `{"data":[{"id":"p/m","pricing":{"prompt":"0.000001","completion":"0.000002"}}]}`

// priceRunner is a runner with a virtual key whose gateway lists models.
func priceRunner(t *testing.T, models func(*http.Request) (*http.Response, error)) (runner *Runner, stdout, stderr *bytes.Buffer) {
	t.Helper()
	testenv.SetHome(t, t.TempDir())
	t.Setenv("PATH", t.TempDir()) // no installed agent to check the version of
	t.Setenv("BIFROST_VIRTUAL_KEY", "sk-bf-prices")
	runner, stdout, _ = newTestRunner(t, testRoundTripFunc(models))
	stderr = &bytes.Buffer{}
	runner.ErrOut = stderr
	return runner, stdout, stderr
}

// configuredFile returns one of the files configure wrote for agent.
func configuredFile(t *testing.T, agent string) string {
	t.Helper()
	paths, err := nativeConfigPaths(agent)
	if err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(paths[0])
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

// TestConfigureWritesGatewayPrices covers configure for both agents that record costs.
func TestConfigureWritesGatewayPrices(t *testing.T) {
	for agent, wants := range map[string][]string{
		"pi":       {`"input": 1`, `"output": 2`, `"cacheRead": 1`, `"cacheWrite": 1`},
		"opencode": {`"input": 1`, `"output": 2`, `"cache_read": 1`, `"cache_write": 1`},
	} {
		t.Run(agent, func(t *testing.T) {
			runner, _, stderr := priceRunner(t, func(request *http.Request) (*http.Response, error) {
				return jsonResponse(request, pricedModels), nil
			})
			if err := runner.Run(context.Background(), []string{"configure", agent, "--model", "p/m"}); err != nil {
				t.Fatal(err)
			}
			body := configuredFile(t, agent)
			for _, want := range wants {
				if !strings.Contains(body, want) {
					t.Errorf("config lacks %s:\n%s", want, body)
				}
			}
			if stderr.Len() != 0 {
				t.Errorf("stderr = %q", stderr.String())
			}
		})
	}
}

// TestConfigureSucceedsWithoutPrices warns and writes no cost when the fetch fails.
func TestConfigureSucceedsWithoutPrices(t *testing.T) {
	for _, agent := range []string{"pi", "opencode"} {
		t.Run(agent, func(t *testing.T) {
			runner, _, stderr := priceRunner(t, func(request *http.Request) (*http.Response, error) {
				response := jsonResponse(request, `{}`)
				response.StatusCode = http.StatusInternalServerError
				return response, nil
			})
			if err := runner.Run(context.Background(), []string{"configure", agent, "--model", "p/m"}); err != nil {
				t.Fatal(err)
			}
			if body := configuredFile(t, agent); strings.Contains(body, `"cost"`) {
				t.Errorf("config has a cost:\n%s", body)
			}
			if !strings.Contains(stderr.String(), "warning: gateway models unavailable") {
				t.Errorf("stderr = %q", stderr.String())
			}
		})
	}
}

// TestConfigureListsGatewayChatModels covers the list, the default, an unpriced
// model and unconfigure.
func TestConfigureListsGatewayChatModels(t *testing.T) {
	const models = `{"data":[{"id":"p/a","pricing":{"prompt":"0.000001","completion":"0.000002"}},{"id":"p/b"},{"id":"p/embed","supported_methods":["embedding"]}]}`
	for agent, selected := range map[string]string{"pi": `"defaultModel": "p/a"`, "opencode": `"model": "bifrost/p/a"`} {
		t.Run(agent, func(t *testing.T) {
			runner, _, stderr := priceRunner(t, func(request *http.Request) (*http.Response, error) {
				return jsonResponse(request, models), nil
			})
			paths, err := nativeConfigPaths(agent)
			if err != nil {
				t.Fatal(err)
			}
			if err := runner.Run(context.Background(), []string{"configure", agent, "--model", "p/a"}); err != nil {
				t.Fatal(err)
			}
			var written strings.Builder
			for _, path := range paths {
				body, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				written.Write(body)
			}
			body := written.String()
			if !strings.Contains(body, `"p/b"`) || strings.Contains(body, "p/embed") || !strings.Contains(body, selected) {
				t.Errorf("config:\n%s", body)
			}
			if stderr.Len() != 0 {
				t.Errorf("stderr = %q", stderr.String())
			}
			if err := runner.Run(context.Background(), []string{"unconfigure", agent}); err != nil {
				t.Fatal(err)
			}
			for _, path := range paths {
				if _, err := os.Stat(path); !os.IsNotExist(err) {
					t.Errorf("%s remains: %v", path, err)
				}
			}
		})
	}
}

// TestDirectLaunchWritesGatewayPrices reads the config a launched Pi receives.
func TestDirectLaunchWritesGatewayPrices(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX executable fixture")
	}
	runner, _, _ := priceRunner(t, func(request *http.Request) (*http.Response, error) {
		return jsonResponse(request, pricedModels), nil
	})
	bin := t.TempDir()
	seen := filepath.Join(bin, "models.json")
	script := "#!/bin/sh\n/bin/cp \"$PI_CODING_AGENT_DIR/models.json\" '" + seen + "'\n"
	if err := os.WriteFile(filepath.Join(bin, "pi"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	if err := runner.Run(context.Background(), []string{"pi", "--model", "p/m"}); err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(seen)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), `"output": 2`) {
		t.Errorf("launch config lacks the price:\n%s", body)
	}
}

// TestClaudePricingPrintsManagedSettings covers the snippet: one row per priced
// model on stdout, the install path on stderr.
func TestClaudePricingPrintsManagedSettings(t *testing.T) {
	runner, stdout, stderr := priceRunner(t, func(request *http.Request) (*http.Response, error) {
		return jsonResponse(request, `{"data":[{"id":"p/m","pricing":{"prompt":"0.0000006","completion":"0.0000022","input_cache_read":"0.00000011","input_cache_write":"0.00000075"}},{"id":"p/unpriced"}]}`), nil
	})
	if err := runner.Run(context.Background(), []string{"models", "claude-pricing"}); err != nil {
		t.Fatal(err)
	}
	var got map[string]map[string]map[string]map[string]float64
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, stdout)
	}
	want := map[string]map[string]float64{"p/m": {
		"input": 0.6, "output": 2.2, "cacheRead": 0.11, "cacheWrite": 0.75, "cacheWrite5m": 0.75, "cacheWrite1h": 0.75,
	}}
	if !reflect.DeepEqual(got["modelPricing"]["overrides"], want) {
		t.Errorf("overrides = %v, want %v", got["modelPricing"]["overrides"], want)
	}
	if !strings.Contains(stderr.String(), "managed-settings.json") {
		t.Errorf("stderr lacks the install path: %q", stderr)
	}
}

// TestClaudePricingFailsWithoutPrices prints no JSON when there is nothing to price.
func TestClaudePricingFailsWithoutPrices(t *testing.T) {
	for name, status := range map[string]int{"no priced model": http.StatusOK, "failed fetch": http.StatusInternalServerError} {
		t.Run(name, func(t *testing.T) {
			runner, stdout, _ := priceRunner(t, func(request *http.Request) (*http.Response, error) {
				response := jsonResponse(request, `{"data":[{"id":"p/unpriced"}]}`)
				response.StatusCode = status
				return response, nil
			})
			if err := runner.Run(context.Background(), []string{"models", "claude-pricing"}); err == nil {
				t.Error("want an error")
			}
			if stdout.Len() != 0 {
				t.Errorf("stdout = %q", stdout)
			}
		})
	}
}

// TestClaudePricingHonoursQuiet prints nothing on success with --quiet.
func TestClaudePricingHonoursQuiet(t *testing.T) {
	runner, stdout, stderr := priceRunner(t, func(request *http.Request) (*http.Response, error) {
		return jsonResponse(request, pricedModels), nil
	})
	if err := runner.Run(context.Background(), []string{"--quiet", "models", "claude-pricing"}); err != nil {
		t.Fatal(err)
	}
	if stdout.Len() != 0 || stderr.Len() != 0 {
		t.Errorf("stdout = %q, stderr = %q", stdout, stderr)
	}
}
