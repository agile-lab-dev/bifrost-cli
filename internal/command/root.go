// Package command implements the non-interactive Bifrost command tree.
package command

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"

	"github.com/maximhq/bifrost/cli/internal/app"
	"github.com/maximhq/bifrost/cli/internal/client"
	"github.com/maximhq/bifrost/cli/internal/harness"
	"github.com/maximhq/bifrost/cli/internal/output"
	"github.com/maximhq/bifrost/cli/internal/secrets"
	"github.com/maximhq/bifrost/cli/internal/update"
)

// BuildInfo contains version metadata injected while building the CLI.
type BuildInfo struct {
	Version string
	Commit  string
}

// Process exit codes, as returned by ExitCode.
const (
	ExitSuccess       = 0
	ExitGeneral       = 1
	ExitAuthorization = 3
	ExitNotFound      = 4
	ExitConflict      = 5
	ExitUnavailable   = 6
)

// ExitCode maps common gateway failures to stable process exit codes.
func ExitCode(err error) int {
	if err == nil {
		return ExitSuccess
	}
	var apiErr *client.APIError
	if errors.As(err, &apiErr) {
		switch apiErr.StatusCode {
		case http.StatusUnauthorized, http.StatusForbidden:
			return ExitAuthorization
		case http.StatusNotFound:
			return ExitNotFound
		case http.StatusConflict:
			return ExitConflict
		default:
			if apiErr.StatusCode >= http.StatusInternalServerError {
				return ExitUnavailable
			}
		}
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return ExitUnavailable
	}
	var operationErr *net.OpError
	if errors.As(err, &operationErr) {
		return ExitUnavailable
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return ExitUnavailable
	}
	return ExitGeneral
}

// SecretStore abstracts keyring access for commands and tests.
type SecretStore interface {
	Get(profileID string, kind secrets.Kind) (string, error)
	Set(profileID string, kind secrets.Kind, value string) error
	Delete(profileID string, kind secrets.Kind) error
}

// Runner owns the command dependencies and input/output streams.
type Runner struct {
	In         io.Reader
	Out        io.Writer
	ErrOut     io.Writer
	Build      BuildInfo
	Secrets    SecretStore
	HTTPClient *http.Client
	StatePath  string
	// lookupConfigHarness resolves the agent configure writes; nil means
	// harness.Get, and tests wrap its writer.
	lookupConfigHarness func(string) (harness.Harness, bool)
	// OpenBrowser overrides the platform browser launcher; tests replace it.
	OpenBrowser func(string) error
	// checkOnly stops an invocation once its syntax is validated; see check.go.
	checkOnly bool
}

// New creates a command runner backed by the system keyring.
func New(in io.Reader, out, errOut io.Writer, build BuildInfo) *Runner {
	return &Runner{In: in, Out: out, ErrOut: errOut, Build: build, Secrets: secrets.Keyring{}}
}

// setDefaults fills the dependencies a zero Runner lacks.
func (r *Runner) setDefaults() {
	if r.In == nil {
		r.In = os.Stdin
	}
	if r.Out == nil {
		r.Out = os.Stdout
	}
	if r.ErrOut == nil {
		r.ErrOut = os.Stderr
	}
	if r.Secrets == nil {
		r.Secrets = secrets.Keyring{}
	}
}

// Run dispatches one invocation while preserving the legacy launcher behavior.
func (r *Runner) Run(ctx context.Context, args []string) error {
	r.setDefaults()
	if len(args) == 0 || isLegacyLauncherInvocation(args) {
		return r.runLauncher(ctx, args)
	}

	globals, remaining, err := r.parseGlobals(args)
	if err != nil {
		return err
	}
	if len(remaining) == 0 {
		return r.runLauncher(ctx, nil)
	}
	name := remaining[0]
	commandArgs := remaining[1:]
	if usage, ok := actionHelp(name, commandArgs); ok {
		return r.printUsage(usage)
	}
	switch name {
	case "help", "--help", "-h":
		return r.printHelp()
	case "version":
		_, err := fmt.Fprintf(r.Out, "bifrost %s (%s)\n", r.Build.Version, r.Build.Commit)
		return err
	case "update":
		if err := r.stop(); err != nil {
			return err
		}
		_, err := update.RunSelfUpdate(r.Out, r.Build.Version)
		return err
	case "launch":
		return r.runLauncher(ctx, commandArgs)
	case "context":
		format, formatErr := output.ParseFormat(globals.Output)
		if formatErr != nil {
			return formatErr
		}
		return ignoreFlagHelp(r.runContext(ctx, commandArgs, globals, format))
	case "completion":
		return r.runCompletion(commandArgs)
	}
	if name == "api" && (len(commandArgs) == 0 || commandArgs[0] != "call") {
		format, formatErr := output.ParseFormat(globals.Output)
		if formatErr != nil {
			return formatErr
		}
		return ignoreFlagHelp(r.runAPI(ctx, &environment{Output: format}, commandArgs))
	}
	if name == "resources" {
		format, formatErr := output.ParseFormat(globals.Output)
		if formatErr != nil {
			return formatErr
		}
		return ignoreFlagHelp(r.runResources(format, commandArgs))
	}
	if supportsOfflineHelp(name) && isHelpRequest(commandArgs) && !bareInvocationRuns(name, commandArgs) {
		return r.runCommandHelp(ctx, name, commandArgs, globals.Output)
	}

	if spec, ok := commandSpecs[name]; ok {
		env, envErr := r.resolveEnvironment(globals, spec.credentials(commandArgs))
		if envErr != nil {
			return envErr
		}
		return ignoreFlagHelp(spec.handler(r, ctx, env, commandArgs))
	}
	if _, ok := harness.Get(name); ok {
		env, envErr := r.resolveEnvironment(globals, credentialsInference)
		if envErr != nil {
			return envErr
		}
		return ignoreFlagHelp(r.runHarness(ctx, env, append([]string{name}, normalizeHarnessAliasArgs(commandArgs)...)))
	}
	if _, ok := resourceRegistry[name]; ok {
		env, envErr := r.resolveEnvironment(globals, resourceCredentialRequirements(name, commandArgs))
		if envErr != nil {
			return envErr
		}
		return ignoreFlagHelp(r.runResource(ctx, env, name, commandArgs))
	}
	return unknownName(name)
}

// unknownName rejects a first argument that is neither a command nor a flag.
func unknownName(name string) error {
	if strings.HasPrefix(name, "-") {
		return fmt.Errorf("unknown flag %q; run 'bifrost help'", name)
	}
	return fmt.Errorf("unknown command %q; run 'bifrost help'", name)
}

// launcherFlags binds the launcher's flags to options. The docs list them.
func launcherFlags(options *app.Options) *flag.FlagSet {
	fs := flag.NewFlagSet("bifrost launch", flag.ContinueOnError)
	fs.StringVar(&options.Config, "config", "", "path to config.json")
	fs.BoolVar(&options.NoResume, "no-resume", false, "skip resume flow and open setup")
	fs.StringVar(&options.Worktree, "worktree", "", "create a git worktree for the session")
	return fs
}

// runLauncher parses the legacy launcher flags and opens the existing TUI.
func (r *Runner) runLauncher(ctx context.Context, args []string) error {
	var options app.Options
	fs := launcherFlags(&options)
	fs.SetOutput(r.ErrOut)
	if err := r.parse(fs, args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if len(fs.Args()) > 0 {
		return fmt.Errorf("unexpected launcher arguments: %s", strings.Join(fs.Args(), " "))
	}
	options.Version, options.Commit = r.Build.Version, r.Build.Commit
	application := app.New(r.In, r.Out, r.ErrOut, options)
	return application.Run(ctx)
}
