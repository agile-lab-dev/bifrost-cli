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
	"os/exec"
	"strings"

	"github.com/maximhq/bifrost/cli/internal/app"
	"github.com/maximhq/bifrost/cli/internal/client"
	"github.com/maximhq/bifrost/cli/internal/harness"
	"github.com/maximhq/bifrost/cli/internal/mcp"
	"github.com/maximhq/bifrost/cli/internal/output"
	"github.com/maximhq/bifrost/cli/internal/secrets"
	"github.com/maximhq/bifrost/cli/internal/update"
	"github.com/maximhq/bifrost/cli/internal/worktree"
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
	// copyToClipboard and atTerminal override the system clipboard and whether
	// In is a terminal; tests replace them.
	copyToClipboard func(string) error
	atTerminal      func() bool
	// checkOnly stops an invocation once its syntax is validated; see check.go.
	checkOnly bool
	// worktrees locates and creates worktrees for `bifrost run --worktree`;
	// nil means the real git commands.
	worktrees worktree.Locate
	// runClaude runs claude for the MCP server that configure saves; nil, as in
	// tests, saves none.
	runClaude mcp.Run
	// chooser and runSession replace the launcher's screen and the agent
	// process; nil means the real ones.
	chooser    app.Chooser
	runSession app.Session
}

// New creates a command runner backed by the system keyring.
func New(in io.Reader, out, errOut io.Writer, build BuildInfo) *Runner {
	return &Runner{In: in, Out: out, ErrOut: errOut, Build: build, Secrets: secrets.Keyring{}, runClaude: (*exec.Cmd).Output}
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
	if r.worktrees.Existing == nil && r.worktrees.Create == nil {
		r.worktrees = worktree.DefaultLocate()
	}
}

// Run dispatches one invocation while preserving the legacy launcher behavior.
func (r *Runner) Run(ctx context.Context, args []string) error {
	r.setDefaults()
	globals, remaining, err := r.parseGlobals(args)
	if flags, agent, ok := leadingAgent(remaining); ok && err == nil {
		return r.dispatchAgent(ctx, globals, flags, agent)
	}
	if err != nil {
		return err
	}
	if len(remaining) == 0 || isLegacyLauncherInvocation(remaining) {
		return r.runLauncher(ctx, globals, remaining)
	}
	name, commandArgs := remaining[0], remaining[1:]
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
		return r.runLauncher(ctx, globals, commandArgs)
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
	if _, ok := resourceRegistry[name]; ok {
		env, envErr := r.resolveEnvironment(globals, resourceCredentialRequirements(name, commandArgs))
		if envErr != nil {
			return envErr
		}
		return ignoreFlagHelp(r.runResource(ctx, env, name, commandArgs))
	}
	return unknownName(name)
}

// leadingAgent splits a command line that names an agent: what comes before it
// may only be `run` and launcher flags. agent starts with the agent's name.
func leadingAgent(args []string) (flags, agent []string, ok bool) {
	launcher := launcherFlags(&app.Options{})
	run := false
	for index := 0; index < len(args); index++ {
		argument := args[index]
		if _, found := harness.Get(argument); found {
			return flags, args[index:], true
		}
		if argument == "run" && !run {
			run = true
			continue
		}
		name, _, inline := strings.Cut(argument, "=")
		dashed := strings.HasPrefix(name, "-")
		known := launcher.Lookup(strings.TrimLeft(name, "-"))
		if !dashed || known == nil {
			break
		}
		flags = append(flags, argument)
		if !inline && !isBoolFlag(known) && index+1 < len(args) {
			index++
			flags = append(flags, args[index])
		}
	}
	return nil, nil, false
}

// dispatchAgent runs the agent that a command line names. Of the launcher flags
// before it, the worktree and the project apply: they are run flags too.
func (r *Runner) dispatchAgent(ctx context.Context, globals globalOptions, flags, agent []string) error {
	if len(agent) > 1 && isHelpFlag(agent[1]) {
		return r.runCommandHelp(ctx, agent[0], agent[1:], globals.Output)
	}
	var options app.Options
	fs := launcherFlags(&options)
	fs.SetOutput(r.ErrOut)
	if err := fs.Parse(flags); err != nil {
		return err
	}
	var err error
	var forwarded []string
	fs.Visit(func(f *flag.Flag) {
		switch {
		case f.Name == "worktree" || f.Name == "project-id" || f.Name == "project-name":
			if value := f.Value.String(); value != "" || f.Name != "worktree" {
				forwarded = append(forwarded, "--"+f.Name, value)
			}
		case err == nil:
			err = fmt.Errorf("--%s applies to the launcher only; remove it or the agent name", f.Name)
		}
	})
	if err != nil {
		return err
	}
	args := append(forwarded, agent[1:]...)
	return r.dispatchHarness(ctx, globals, agent[0], args)
}

// dispatchHarness runs an agent named directly, as an alias or after \`run\`.
func (r *Runner) dispatchHarness(ctx context.Context, globals globalOptions, name string, commandArgs []string) error {
	normalized := append([]string{name}, normalizeHarnessAliasArgs(commandArgs)...)
	if err := r.checkWorktreeFlagsEarly(normalized); err != nil {
		return err
	}
	if err := r.adoptConfigFile(globals); err != nil {
		return err
	}
	env, envErr := r.resolveEnvironment(globals, credentialsInference)
	if envErr != nil {
		return envErr
	}
	return ignoreFlagHelp(r.runHarness(ctx, env, normalized))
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
	fs.StringVar(&options.Worktree, "worktree", "", "start the agent in a worktree named NAME")
	options.Project.BindFlags(fs)
	return fs
}

// runLauncher parses the launcher flags and opens the TUI.
func (r *Runner) runLauncher(ctx context.Context, globals globalOptions, args []string) error {
	var options app.Options
	fs := launcherFlags(&options)
	fs.SetOutput(r.ErrOut)
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if globals.BaseURL != nil {
		return errors.New("the launcher does not take --base-url; edit the URL with 'u', or choose a context with --context")
	}
	if r.checkOnly && fs.NArg() == 0 {
		return errParsed
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("unexpected launcher arguments: %s", strings.Join(fs.Args(), " "))
	}
	if err := options.Project.ValidateFlags(fs); err != nil {
		return err
	}
	options.Version, options.Commit = r.Build.Version, r.Build.Commit
	options.ContextName = globals.ContextName
	options.StatePath, options.HTTPClient = r.StatePath, r.HTTPClient
	options.Chooser, options.Session = r.chooser, r.runSession
	application := app.New(r.Out, r.ErrOut, options)
	return application.Run(ctx)
}
