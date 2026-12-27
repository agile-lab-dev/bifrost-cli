package command

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"slices"
	"strings"

	"github.com/maximhq/bifrost/cli/internal/harness"
	"github.com/maximhq/bifrost/cli/internal/output"
)

// ignoreFlagHelp treats an already-printed subcommand usage message as a
// successful invocation while preserving every other parse or runtime error.
func ignoreFlagHelp(err error) error {
	if errors.Is(err, flag.ErrHelp) {
		return nil
	}
	return err
}

// isHelpRequest reports whether a command invocation only asks for usage information.
func isHelpRequest(args []string) bool {
	return len(args) == 0 || isHelpFlag(args[0])
}

// isHelpFlag reports whether arg asks for usage information.
func isHelpFlag(arg string) bool {
	return arg == "--help" || arg == "-h"
}

// actionUsage maps a command, or a command and action, without a flag set of
// its own to its usage line.
var actionUsage = map[string]string{
	"update":                    "bifrost update",
	"completion":                "bifrost completion <bash|zsh|fish>",
	"auth status":               "bifrost auth status",
	"auth logout":               "bifrost auth logout",
	"auth whoami":               "bifrost auth whoami",
	"auth clear-selection":      "bifrost auth clear-selection",
	"auth clear-virtual-key":    "bifrost auth clear-virtual-key",
	"auth clear-management-key": "bifrost auth clear-management-key",
	"auth select-virtual-key":   "bifrost auth select-virtual-key <id>",
	"config get":                "bifrost config get [base-url|default-model|context]",
	"config set":                "bifrost config set <base-url|default-model> <value>",
	"config unset":              "bifrost config unset <default-model>",
}

// actionHelp returns the usage line when --help or -h follows a command or
// action listed in actionUsage.
func actionHelp(name string, args []string) (string, bool) {
	usage, ok := actionUsage[name]
	if !ok && len(args) > 0 {
		usage, ok = actionUsage[name+" "+args[0]]
	}
	return usage, ok && slices.ContainsFunc(args, isHelpFlag)
}

// printUsage writes one usage line.
func (r *Runner) printUsage(usage string) error {
	_, err := fmt.Fprintf(r.Out, "Usage: %s\n", usage)
	return err
}

// bareInvocationRuns reports whether a zero-argument invocation of name runs
// its primary action instead of showing offline help. "usage" defaults to
// its summary view, and a harness alias (claude, codex, ...) defaults to
// launching the agent — both are legitimate zero-argument invocations,
// unlike every other offline-help command where zero arguments means "show
// usage." An explicit --help/-h still shows help for either.
func bareInvocationRuns(name string, args []string) bool {
	if len(args) != 0 {
		return false
	}
	if name == "usage" || name == "status" || name == "doctor" {
		return true
	}
	_, ok := harness.Get(name)
	return ok
}

// supportsOfflineHelp reports whether a command has a help path independent of a gateway.
func supportsOfflineHelp(name string) bool {
	if _, ok := resourceRegistry[name]; ok {
		return true
	}
	if spec, ok := commandSpecs[name]; ok {
		return spec.offlineHelp
	}
	_, ok := harness.Get(name)
	return ok
}

// runCommandHelp renders command-specific help without requiring a configured gateway.
func (r *Runner) runCommandHelp(ctx context.Context, name string, args []string, formatValue string) error {
	format, err := output.ParseFormat(formatValue)
	if err != nil {
		return err
	}
	env := &environment{Output: format}
	if _, ok := resourceRegistry[name]; ok {
		return r.runResource(ctx, env, name, args)
	}
	if spec, ok := commandSpecs[name]; ok && spec.offlineHelp {
		return spec.handler(r, ctx, env, args)
	}
	if _, ok := harness.Get(name); ok {
		_, err := fmt.Fprintf(r.Out, "Usage: bifrost %s [--model MODEL] [--project-id ID|--project-name NAME] [--worktree NAME] [--skip-verify] [-- agent arguments]\n", name)
		return err
	}
	return fmt.Errorf("unknown command %q; run 'bifrost help'", name)
}

// helpEntry is one line of the help overview and of the CLI reference page.
type helpEntry struct{ name, text string }

var helpGlobalFlags = []helpEntry{
	{"--context NAME", "Select a named gateway context"},
	{"--base-url URL", "Override the gateway URL"},
	{"--output FORMAT", "table, json, yaml, or raw"},
	{"--timeout DURATION", "Request timeout; header timeout for streams (default " + defaultTimeout.String() + ")"},
	{"--debug", "Print request diagnostics"},
	{"--quiet", "Suppress successful response output"},
}

var helpCommands = []helpEntry{
	{"launch", "Open the coding-agent launcher"},
	{"run", "Run a coding agent directly"},
	{"claude, codex", "Direct coding-agent aliases"},
	{"gemini, opencode", "Direct coding-agent aliases"},
	{"pi, antigravity", "Direct coding-agent aliases (also anti-gravity, agy, AGUI)"},
	{"copilot", "Direct coding-agent alias"},
	{"configure", "Persist reversible coding-agent or VS Code configuration"},
	{"unconfigure", "Restore coding-agent or VS Code configuration from a receipt"},
	{"context", "Manage gateway contexts"},
	{"config", "Get or set local context defaults"},
	{"auth", "Manage context credentials and sessions"},
	{"usage", "Show user-scoped budgets, rate limits, and usage"},
	{"status, doctor", "Inspect gateway connectivity and authentication"},
	{"resources", "Discover first-class resource commands"},
	{"models", "List and inspect models"},
	{"providers", "Manage providers"},
	{"credentials", "Manage provider credentials"},
	{"virtual-keys", "Manage inference virtual keys"},
	{"keys", "Short alias for virtual-keys"},
	{"management-keys", "Manage Enterprise administrative API keys"},
	{"teams, customers", "Manage governance entities"},
	{"users", "Manage Enterprise users"},
	{"business-units", "Manage Enterprise business units"},
	{"roles", "Manage Enterprise RBAC roles"},
	{"model-configs", "Manage governance model configurations"},
	{"pricing-overrides", "Manage model pricing overrides"},
	{"prompts, skills", "Manage reusable gateway content"},
	{"plugins, webhooks", "Manage gateway extensions"},
	{"mcp-clients", "Manage MCP gateway connections"},
	{"virtual-mcps", "Manage virtual MCP servers"},
	{"alert-rules", "Manage Enterprise alerting"},
	{"guardrails", "Manage Enterprise guardrails"},
	{"devices, edge", "Manage Enterprise agent fleet policy"},
	{"logs, mcp-logs", "Query observability data"},
	{"chat", "Create a chat completion"},
	{"infer", "Invoke a canonical inference endpoint"},
	{"request", "Call any gateway-relative HTTP endpoint"},
	{"http request", "Structured alias for request"},
	{"api", "Discover and call bundled OpenAPI operations"},
	{"update, version", "Update or inspect this CLI"},
	{"completion", "Generate shell completion"},
}

var helpExitCodes = []struct {
	code int
	text string
}{
	{ExitSuccess, "success"},
	{ExitGeneral, "general/usage error"},
	{ExitAuthorization, "authentication/authorization"},
	{ExitNotFound, "not found"},
	{ExitConflict, "conflict"},
	{ExitUnavailable, "timeout or gateway/server unavailable"},
}

// printHelp writes the stable top-level command overview.
func (r *Runner) printHelp() error {
	var help strings.Builder
	help.WriteString("Bifrost CLI\n\nUsage:\n  bifrost [launcher flags]\n  bifrost [global flags] <command> [arguments]\n")
	for _, section := range []struct {
		title   string
		entries []helpEntry
	}{{"Global flags", helpGlobalFlags}, {"Commands", helpCommands}} {
		fmt.Fprintf(&help, "\n%s:\n", section.title)
		for _, entry := range section.entries {
			fmt.Fprintf(&help, "  %-20s %s\n", entry.name, entry.text)
		}
	}
	help.WriteString("\nExit codes:")
	for index, exit := range helpExitCodes {
		separator := "; "
		if index%3 == 0 {
			separator = "\n  "
		}
		fmt.Fprintf(&help, "%s%d %s", separator, exit.code, exit.text)
	}
	help.WriteString("\n\nRun 'bifrost <command> --help' for command-specific help.\n")
	_, err := fmt.Fprint(r.Out, help.String())
	return err
}
