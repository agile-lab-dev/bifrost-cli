// Package runtime prepares a coding agent's environment and arguments and runs it.
package runtime

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/maximhq/bifrost/cli/internal/apis"
	"github.com/maximhq/bifrost/cli/internal/config"
	"github.com/maximhq/bifrost/cli/internal/envvar"
	"github.com/maximhq/bifrost/cli/internal/harness"
)

// claudeRoleEnv lists the model variables a launch set, for nested launches.
const claudeRoleEnv = envvar.ClaudeRoleEnv

// LaunchSpec holds the parameters needed to launch a harness subprocess.
type LaunchSpec struct {
	Project      config.Project
	Harness      harness.Harness
	BaseURL      string
	VirtualKey   string
	AgentToken   string
	Context      string
	StatePath    string
	Model        string
	ClaudeModels map[string]string // per-role models; Claude only
	// Dir is where the agent runs; empty means the current directory.
	Dir  string
	Args []string
	// Models tells the harnesses that list models what the gateway offers.
	Models harness.ModelLookup
	// MCP gives Claude Code the gateway's MCP server for this run.
	MCP bool
}

// BuildEnv constructs the environment variables for the harness process,
// including the provider endpoint, API key, and model overrides.
func BuildEnv(spec LaunchSpec) ([]string, error) {
	endpoint, err := apis.BuildEndpoint(spec.BaseURL, spec.Harness.BasePath)
	if err != nil {
		return nil, err
	}
	env := os.Environ()
	// Provider credentials inherited from the parent shell must never win over
	// the Bifrost credential selected for this launch.
	env = unsetEnv(env, spec.Harness.APIKeyEnv, spec.Harness.AgentTokenEnv)
	env = setEnv(env, spec.Harness.BaseURLEnv, endpoint)

	if spec.Harness.AuthCommandEnv != "" {
		if env, err = setAuthCommand(spec, env); err != nil {
			return nil, err
		}
	} else if !spec.Harness.CredentialCommand {
		agentToken := strings.TrimSpace(spec.AgentToken)
		if agentToken != "" && spec.Harness.AgentTokenEnv != "" {
			env = setEnv(env, spec.Harness.AgentTokenEnv, agentToken)
		} else if vk := strings.TrimSpace(spec.VirtualKey); vk != "" {
			env = setEnv(env, spec.Harness.APIKeyEnv, vk)
		}
	}
	env = dropUnselectedCredentials(spec, env)
	model := strings.TrimSpace(spec.Model)
	if model != "" {
		env = setEnv(env, envvar.Model, model)
		if spec.Harness.ModelEnv != "" {
			env = setEnv(env, spec.Harness.ModelEnv, model)
		}
	}

	// Mark session as running inside bifrost
	env = setEnv(env, envvar.Session, "1")
	env = setEnv(env, envvar.BaseURL, spec.BaseURL)
	if strings.TrimSpace(spec.Context) != "" {
		env = setEnv(env, envvar.Context, spec.Context)
	}
	if strings.TrimSpace(spec.StatePath) != "" {
		env = setEnv(env, envvar.StatePath, spec.StatePath)
	}
	return env, nil
}

// dropUnselectedCredentials removes the exported credentials that are not the
// launch's, so a nested bifrost uses the one chosen for it. An exported key
// would also beat the stored session of a launch that uses it.
func dropUnselectedCredentials(spec LaunchSpec, env []string) []string {
	token := strings.TrimSpace(spec.AgentToken)
	if strings.TrimSpace(lookupEnv(env, envvar.AgentToken)) != token {
		env = unsetEnv(env, envvar.AgentToken)
	}
	storedSession := token != "" && spec.Harness.AgentTokenEnv != "" && lookupEnv(env, envvar.AgentToken) == ""
	if storedSession || strings.TrimSpace(lookupEnv(env, envvar.VirtualKey)) != strings.TrimSpace(spec.VirtualKey) {
		env = unsetEnv(env, envvar.VirtualKey)
	}
	return env
}

// AuthCommand returns the arguments that make executable print the current
// credential: the context's SSO token, otherwise its virtual key. Both flags are
// always given, so the environment of the caller does not choose the gateway.
func AuthCommand(executable, contextID, baseURL string) []string {
	return []string{executable, "--context=" + contextID, "--base-url=" + baseURL, "auth", "print-token", "--allow-virtual-key"}
}

// setAuthCommand passes the credential command of this launch to the agent.
func setAuthCommand(spec LaunchSpec, env []string) ([]string, error) {
	command, err := launchAuthCommand(spec)
	if err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(command)
	if err != nil {
		return nil, err
	}
	return setEnv(env, spec.Harness.AuthCommandEnv, string(encoded)), nil
}

// launchAuthCommand returns the credential command of this launch. It is empty
// without a credential, for a gateway that needs none.
func launchAuthCommand(spec LaunchSpec) ([]string, error) {
	if strings.TrimSpace(spec.AgentToken) == "" && strings.TrimSpace(spec.VirtualKey) == "" {
		return []string{}, nil
	}
	executable, err := os.Executable()
	if err != nil {
		return nil, fmt.Errorf("resolve Bifrost executable for %s authentication: %w", spec.Harness.Label, err)
	}
	return AuthCommand(executable, strings.TrimSpace(spec.Context), spec.BaseURL), nil
}

// setEnv replaces an environment entry instead of appending a duplicate whose
// precedence differs across operating systems and child runtimes.
func setEnv(env []string, name, value string) []string {
	if strings.TrimSpace(name) == "" {
		return env
	}
	env = unsetEnv(env, name)
	return append(env, name+"="+value)
}

// unsetEnv removes environment entries case-insensitively for Windows parity.
func unsetEnv(env []string, names ...string) []string {
	remove := make(map[string]struct{}, len(names))
	for _, name := range names {
		if name = strings.TrimSpace(name); name != "" {
			remove[strings.ToLower(name)] = struct{}{}
		}
	}
	filtered := env[:0]
	for _, entry := range env {
		name, _, _ := strings.Cut(entry, "=")
		if _, ok := remove[strings.ToLower(name)]; ok {
			continue
		}
		filtered = append(filtered, entry)
	}
	return filtered
}

// PreparedCmd holds a command ready to execute along with any cleanup
// function that should be called after the process exits.
type PreparedCmd struct {
	Cmd     *exec.Cmd
	Cleanup func()
}

// PrepareCommand builds the exec.Cmd for a harness launch, including
// environment variables, pre-launch hooks, and CLI arguments.
func PrepareCommand(ctx context.Context, spec LaunchSpec) (*PreparedCmd, error) {
	if err := harness.ValidateProject(spec.Harness.ID, spec.Project); err != nil {
		return nil, err
	}
	if err := checkProjectLaunch(spec); err != nil {
		return nil, err
	}
	env, err := BuildEnv(spec)
	if err != nil {
		return nil, err
	}

	var cleanupFunctions []func()
	if spec.Harness.PreLaunch != nil {
		var cleanup func()
		if env, cleanup, err = applyPreLaunch(spec, env); err != nil {
			return nil, err
		}
		if cleanup != nil {
			cleanupFunctions = append(cleanupFunctions, cleanup)
		}
	}
	if spec.Harness.ID == "copilot" {
		// Inherited provider variables must not redirect or authenticate the session.
		env = slices.DeleteFunc(env, func(entry string) bool {
			return strings.HasPrefix(strings.ToUpper(entry), "COPILOT_PROVIDER_")
		})
	}
	var managed []string // Claude settings variables this launch decides
	if spec.Harness.ID == "claude" {
		models, err := harness.ResolveClaudeModels(spec.Model, spec.ClaudeModels)
		if err != nil {
			runCleanup(cleanupFunctions)
			return nil, err
		}
		// Drop what an enclosing Bifrost launch set, keeping the user's own.
		env = unsetEnv(env, strings.Split(os.Getenv(claudeRoleEnv), ",")...)
		for name, value := range models {
			env = setEnv(env, name, value)
		}
		env = setEnv(env, claudeRoleEnv, strings.Join(slices.Sorted(maps.Keys(models)), ","))
		managed = slices.Collect(maps.Keys(models))
		if strings.TrimSpace(spec.Model) != "" {
			managed = append(managed, "ANTHROPIC_MODEL")
		}
		if spec.Project != (config.Project{}) {
			managed = append(managed, "ANTHROPIC_CUSTOM_HEADERS")
		}
	}
	env, err = applyProjectEnvironment(spec, env)
	if err != nil {
		runCleanup(cleanupFunctions)
		return nil, err
	}
	settingsArgs, userArgs, settingsCleanup, err := prepareSettings(spec, env, managed)
	if err != nil {
		runCleanup(cleanupFunctions)
		return nil, err
	}
	if settingsCleanup != nil {
		cleanupFunctions = append(cleanupFunctions, settingsCleanup)
	}

	// First, because Claude rejects --settings after a subcommand.
	args := settingsArgs
	if spec.Harness.RunArgsForMod != nil {
		args = append(args, spec.Harness.RunArgsForMod(spec.Model)...)
	}
	args = append(args, userArgs...)

	cmd := exec.CommandContext(ctx, spec.Harness.Binary, args...)
	cmd.Env = env
	cmd.Dir = spec.Dir

	return &PreparedCmd{Cmd: cmd, Cleanup: func() { runCleanup(cleanupFunctions) }}, nil
}

// checkProjectLaunch rejects what a project-scoped launch cannot be combined with.
func checkProjectLaunch(spec LaunchSpec) error {
	if spec.Project == (config.Project{}) {
		return nil
	}
	if spec.Harness.ID == "opencode" && strings.TrimSpace(spec.Model) == "" {
		return fmt.Errorf("project-scoped OpenCode launch requires --model")
	}
	if spec.Harness.ID == "claude" {
		for _, arg := range spec.Args {
			if arg == "--settings" || strings.HasPrefix(arg, "--settings=") {
				return fmt.Errorf("project selection cannot be combined with Claude --settings; put other headers in repository settings")
			}
		}
	}
	if spec.Harness.ID == "opencode" && os.Getenv("OPENCODE_CONFIG_CONTENT") != "" {
		return fmt.Errorf("unset OPENCODE_CONFIG_CONTENT before a project-scoped OpenCode launch")
	}
	return nil
}

// applyPreLaunch runs the harness pre-launch hook and adds its variables to
// env. It returns the hook's cleanup, which may be nil.
func applyPreLaunch(spec LaunchSpec, env []string) ([]string, func(), error) {
	endpoint, err := apis.BuildEndpoint(spec.BaseURL, spec.Harness.BasePath)
	if err != nil {
		return nil, nil, fmt.Errorf("build endpoint for pre-launch: %w", err)
	}
	var credential string
	if spec.Harness.CredentialCommand {
		// The agent's file gets a command that prints the credential instead.
		if credential, err = launchHelperCommand(spec); err != nil {
			return nil, nil, err
		}
	} else {
		if spec.Harness.AgentTokenEnv != "" {
			credential = strings.TrimSpace(spec.AgentToken)
		}
		credential = cmp.Or(credential, strings.TrimSpace(spec.VirtualKey), "dummy-key")
	}
	extraEnv, cleanup, err := spec.Harness.PreLaunch(endpoint, credential, spec.Model, spec.Models)
	if err != nil {
		return nil, nil, fmt.Errorf("pre-launch %s: %w", spec.Harness.Label, err)
	}
	for _, entry := range extraEnv {
		name, value, ok := strings.Cut(entry, "=")
		if !ok || strings.TrimSpace(name) == "" {
			if cleanup != nil {
				cleanup()
			}
			return nil, nil, fmt.Errorf("pre-launch %s returned invalid environment entry %q", spec.Harness.Label, entry)
		}
		env = setEnv(env, name, value)
	}
	return env, cleanup, nil
}

// launchHelperCommand is launchAuthCommand as a shell command, or "" without a
// credential.
func launchHelperCommand(spec LaunchSpec) (string, error) {
	command, err := launchAuthCommand(spec)
	if err != nil || len(command) == 0 {
		return "", err
	}
	return BuildCommandString(command...), nil
}

// CheckLaunchAuthentication reports whether a harness can consume the selected
// credential.
func CheckLaunchAuthentication(agent harness.Harness, agentToken, virtualKey string) error {
	if strings.TrimSpace(agentToken) != "" && strings.TrimSpace(agent.AgentTokenEnv) == "" && strings.TrimSpace(virtualKey) == "" {
		return fmt.Errorf("%s cannot use an Enterprise SSO agent token directly; configure a virtual key with 'bifrost auth set-virtual-key'", agent.Label)
	}
	return nil
}

// prepareSettings hands the launch's settings and credential helper to the harness.
// It returns the arguments that do so and the agent arguments to pass on.
func prepareSettings(spec LaunchSpec, env, managed []string) (settingsArgs, userArgs []string, cleanup func(), err error) {
	switch spec.Harness.ID {
	case "claude":
		userArgs, path, cleanup, err := claudeLaunchSettings(spec, env, managed)
		if err != nil {
			return nil, nil, nil, err
		}
		settingsArgs = []string{"--settings", path}
		if spec.MCP {
			mcpPath, err := writeClaudeMCP(spec, filepath.Dir(path))
			if err != nil {
				cleanup()
				return nil, nil, nil, err
			}
			// One argument: the flag would otherwise take the arguments after it.
			settingsArgs = append(settingsArgs, "--mcp-config="+mcpPath)
		}
		return settingsArgs, userArgs, cleanup, nil
	case "pi":
		// -e loads the extension even with --no-extensions.
		return []string{"-e", filepath.Join(lookupEnv(env, "PI_CODING_AGENT_DIR"), harness.PiExtensionName)}, spec.Args, nil, nil
	}
	return nil, spec.Args, nil, nil
}

func runCleanup(functions []func()) {
	for index := len(functions) - 1; index >= 0; index-- {
		functions[index]()
	}
}

// RunInteractive launches the harness as an interactive subprocess with full
// TTY access. It prints a bifrost banner before launch and a summary after exit.
func RunInteractive(ctx context.Context, stdout, _ io.Writer, spec LaunchSpec) error {
	p, err := PrepareCommand(ctx, spec)
	if err != nil {
		return err
	}
	if p.Cleanup != nil {
		defer p.Cleanup()
	}

	fmt.Fprint(stdout, renderBanner(spec))

	if err := runWithPTY(ctx, stdout, p.Cmd); err != nil {
		fmt.Fprintf(stdout, "\n\033[36mbifrost>\033[0m session ended with error: %v\n", err)
		return fmt.Errorf("run harness: %w", err)
	}
	fmt.Fprintf(stdout, "\n\033[36mbifrost>\033[0m session ended\n")
	return nil
}

// renderBanner builds the pre-launch info box showing harness, model,
// endpoint, and the equivalent command.
func renderBanner(spec LaunchSpec) string {
	endpoint, err := apis.BuildEndpoint(spec.BaseURL, spec.Harness.BasePath)
	if err != nil {
		endpoint = spec.BaseURL + " (invalid)"
	}

	authStatus := "none"
	if strings.TrimSpace(spec.AgentToken) != "" {
		authStatus = "Enterprise SSO"
	} else if strings.TrimSpace(spec.VirtualKey) != "" {
		authStatus = "virtual key"
	}

	cmdLine := spec.Harness.Binary
	if spec.Harness.RunArgsForMod != nil {
		if a := spec.Harness.RunArgsForMod(spec.Model); len(a) > 0 {
			cmdLine += " " + strings.Join(a, " ")
		}
	}

	cyan := "\033[36m"
	dim := "\033[2m"
	bold := "\033[1m"
	reset := "\033[0m"

	var b strings.Builder
	b.WriteString("\n")
	b.WriteString(dim + "───────────────────────────────────────────────────" + reset + "\n")
	b.WriteString(cyan + "bifrost>" + reset + " " + bold + spec.Harness.Label + reset + "  " + dim + spec.Model + reset + "\n")
	b.WriteString(dim + "  endpoint : " + reset + endpoint + "\n")
	b.WriteString(dim + "  auth     : " + reset + authStatus + "\n")
	if name, value := spec.Project.Header(); name != "" {
		b.WriteString(dim + "  project  : " + reset + value + " (" + name + ")\n")
	}
	b.WriteString(dim + "  command  : " + reset + cmdLine + "\n")
	b.WriteString(dim + "───────────────────────────────────────────────────" + reset + "\n")
	b.WriteString("\n")
	return b.String()
}
