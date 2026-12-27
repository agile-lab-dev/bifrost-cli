package command

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"runtime"
	"strings"

	"github.com/maximhq/bifrost/cli/internal/apis"
	"github.com/maximhq/bifrost/cli/internal/config"
	"github.com/maximhq/bifrost/cli/internal/output"
)

// claudePrice is a row of Claude Code's modelPricing.overrides, in USD per
// million tokens. Versions before 2.1.334 require cacheWrite, later ones read
// the two durations.
type claudePrice struct {
	Input        float64 `json:"input"`
	Output       float64 `json:"output"`
	CacheRead    float64 `json:"cacheRead"`
	CacheWrite   float64 `json:"cacheWrite"`
	CacheWrite5m float64 `json:"cacheWrite5m"`
	CacheWrite1h float64 `json:"cacheWrite1h"`
}

// claudePricing prints the managed settings that give Claude Code the gateway's
// prices. An admin installs them: Bifrost does not write that file (ADR-0004).
func (r *Runner) claudePricing(ctx context.Context, env *environment, args []string) error {
	fs := flag.NewFlagSet("bifrost models claude-pricing", flag.ContinueOnError)
	fs.SetOutput(r.ErrOut)
	if err := r.parse(fs, args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("unexpected arguments: %s", strings.Join(fs.Args(), " "))
	}
	models, err := fetchModels(ctx, env, config.Project{})
	if err != nil {
		return fmt.Errorf("list models: %w", err)
	}
	prices, err := apis.ParsePrices(models)
	if err != nil {
		return err
	}
	if len(prices) == 0 {
		return errors.New("the gateway lists no priced models")
	}
	overrides := map[string]claudePrice{}
	for id, p := range prices {
		overrides[id] = claudePrice{
			Input: p.Input, Output: p.Output, CacheRead: p.CacheRead,
			CacheWrite: p.CacheWrite, CacheWrite5m: p.CacheWrite, CacheWrite1h: p.CacheWrite,
		}
	}
	if env.Quiet {
		return nil
	}
	settings := map[string]any{"modelPricing": map[string]any{"overrides": overrides}}
	if err := printStructured(r.Out, output.JSON, settings); err != nil {
		return err
	}
	_, err = fmt.Fprintf(r.ErrOut, "Ask an administrator to add this to %s\n", claudeManagedSettingsPath(runtime.GOOS))
	return err
}

// claudeManagedSettingsPath is where Claude Code reads managed settings on goos.
func claudeManagedSettingsPath(goos string) string {
	switch goos {
	case "darwin":
		return "/Library/Application Support/ClaudeCode/managed-settings.json"
	case "windows":
		return `C:\Program Files\ClaudeCode\managed-settings.json`
	default:
		return "/etc/claude-code/managed-settings.json"
	}
}
