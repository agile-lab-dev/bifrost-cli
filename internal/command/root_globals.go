package command

import (
	"flag"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/maximhq/bifrost/cli/internal/app"
	"github.com/maximhq/bifrost/cli/internal/config"
	"github.com/maximhq/bifrost/cli/internal/envvar"
)

// defaultTimeout applies when --timeout is not given.
const defaultTimeout = 30 * time.Second

// globalOptions contains flags shared by all non-interactive commands.
type globalOptions struct {
	ContextName string
	// BaseURL is --base-url as given, nil without the flag.
	BaseURL *string
	Output  string
	Timeout time.Duration
	Debug   bool
	Quiet   bool
}

// normalizeHarnessAliasArgs separates Bifrost wrapper flags from agent-native
// arguments so direct aliases can forward unfamiliar flags without requiring --.
func normalizeHarnessAliasArgs(args []string) []string {
	own := flag.NewFlagSet("bifrost run", flag.ContinueOnError)
	bindHarnessFlags(own, &runFlags{}, &config.Project{})
	prefix := make([]string, 0, len(args))
	for index := 0; index < len(args); index++ {
		argument := args[index]
		if argument == "--" {
			return append(prefix, args[index:]...)
		}
		name := argument
		hasInlineValue := false
		if before, _, ok := strings.Cut(argument, "="); ok {
			name = before
			hasInlineValue = true
		}
		known := own.Lookup(strings.TrimPrefix(name, "--"))
		if known == nil || !strings.HasPrefix(name, "--") {
			return append(append(prefix, "--"), args[index:]...)
		}
		prefix = append(prefix, argument)
		if !hasInlineValue && !isBoolFlag(known) {
			if index+1 >= len(args) {
				return prefix
			}
			index++
			prefix = append(prefix, args[index]) //nolint:gosec // G602: false positive, index+1 < len(args) was checked
		}
	}
	return prefix
}

// isBoolFlag reports whether the flag takes no value.
func isBoolFlag(f *flag.Flag) bool {
	boolean, ok := f.Value.(interface{ IsBoolFlag() bool })
	return ok && boolean.IsBoolFlag()
}

// isLegacyLauncherInvocation distinguishes historic launcher flags from global flags.
func isLegacyLauncherInvocation(args []string) bool {
	if len(args) == 0 {
		return true
	}
	name := args[0]
	if before, _, ok := strings.Cut(name, "="); ok {
		name = before
	}
	flagName, dashed := strings.CutPrefix(name, "-")
	return dashed && launcherFlags(&app.Options{}).Lookup(strings.TrimPrefix(flagName, "-")) != nil
}

// parseGlobals extracts shared flags from anywhere before a passthrough separator.
func (r *Runner) parseGlobals(args []string) (globalOptions, []string, error) {
	var options globalOptions
	globalArgs, remaining, err := splitGlobalArgs(args)
	if err != nil {
		return options, nil, err
	}
	fs := flag.NewFlagSet("bifrost", flag.ContinueOnError)
	fs.SetOutput(r.ErrOut)
	fs.StringVar(&options.ContextName, "context", strings.TrimSpace(os.Getenv(envvar.Context)), "named gateway context")
	baseURL := fs.String("base-url", "", "gateway base URL")
	fs.StringVar(&options.Output, "output", environmentDefault(envvar.Output, "table"), "output format: table, json, yaml, raw")
	fs.DurationVar(&options.Timeout, "timeout", defaultTimeout, "request timeout")
	fs.BoolVar(&options.Debug, "debug", false, "print request diagnostics to stderr")
	fs.BoolVar(&options.Quiet, "quiet", false, "suppress successful response output")
	if err := fs.Parse(globalArgs); err != nil {
		return options, nil, err
	}
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "base-url" {
			options.BaseURL = baseURL
		}
	})
	return options, remaining, nil
}

// The global flags that splitGlobalArgs takes out of a command line.
var globalValueFlags, globalBoolFlags = globalFlagNames()

// globalFlagNames splits the flags that help lists: those shown with a value
// name take a value.
func globalFlagNames() (value, boolean map[string]bool) {
	value, boolean = map[string]bool{}, map[string]bool{}
	for _, entry := range helpGlobalFlags {
		if name, _, takesValue := strings.Cut(entry.name, " "); takesValue {
			value[name] = true
		} else {
			boolean[name] = true
		}
	}
	return value, boolean
}

// splitGlobalArgs removes known global flags while preserving command argument order.
func splitGlobalArgs(args []string) ([]string, []string, error) {
	globalArgs := []string{}
	remaining := []string{}
	for index := 0; index < len(args); index++ {
		argument := args[index]
		// What follows an agent name is the agent's, also after `run` and
		// launcher flags.
		if _, _, ok := leadingAgent(append(slices.Clip(remaining), argument)); ok {
			remaining = append(remaining, args[index:]...)
			break
		}
		if argument == "--" {
			remaining = append(remaining, args[index:]...)
			break
		}
		name := argument
		hasInlineValue := false
		if before, _, ok := strings.Cut(argument, "="); ok {
			name = before
			hasInlineValue = true
		}
		if globalBoolFlags[name] {
			globalArgs = append(globalArgs, argument)
			continue
		}
		if globalValueFlags[name] && !commandOwnsGlobalFlag(remaining, name) {
			globalArgs = append(globalArgs, argument)
			if hasInlineValue {
				continue
			}
			if index+1 >= len(args) {
				return nil, nil, fmt.Errorf("flag %s requires a value", name)
			}
			index++
			globalArgs = append(globalArgs, args[index])
			continue
		}
		remaining = append(remaining, argument)
	}
	return globalArgs, remaining, nil
}

// commandOwnsGlobalFlag identifies flags that intentionally share a name with
// a global flag. Once context add's positional name has been seen, --base-url
// belongs to that command and must remain in its argument list.
func commandOwnsGlobalFlag(commandArgs []string, name string) bool {
	return name == "--base-url" &&
		len(commandArgs) >= 3 &&
		commandArgs[0] == "context" &&
		commandArgs[1] == "add"
}
