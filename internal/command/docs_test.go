package command

import (
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/maximhq/bifrost/cli/internal/app"
	"github.com/maximhq/bifrost/cli/internal/config"
	"github.com/maximhq/bifrost/cli/internal/envvar"
	"github.com/maximhq/bifrost/cli/internal/harness"
	"github.com/maximhq/bifrost/cli/internal/secrets"
	"github.com/maximhq/bifrost/cli/internal/testenv"
)

const docsRoot = "../../website/src/content/docs/"

// checkGeneratedBlock keeps a generated block of a site page current.
// 'go test ./internal/command ./internal/ui/tui ./internal/worktree -run Docs -update'
// rewrites it.
func checkGeneratedBlock(t *testing.T, page, name, want string) {
	t.Helper()
	testenv.CheckGenerated(t, docsRoot+page, name, want, *updateGolden)
}

// code wraps each of a comma-separated list of names in backticks.
func code(names string) string {
	return "`" + strings.ReplaceAll(names, ", ", "`, `") + "`"
}

func TestDocsCLIReference(t *testing.T) {
	var commands, flags, codes [][]string
	aliasRow := false
	for _, command := range helpCommands {
		// The agents table already names every agent: one row stands for them.
		if _, isAgent := harness.Get(strings.Split(command.name, ", ")[0]); !isAgent {
			commands = append(commands, []string{code(command.name), command.text})
		} else if !aliasRow {
			aliasRow = true
			commands = append(commands, []string{code("<agent>"), "Run a [coding agent](/bifrost-cli/guides/coding-agents/#agents) directly"})
		}
	}
	for _, global := range helpGlobalFlags {
		flags = append(flags, []string{code(global.name), global.text})
	}
	for _, exit := range helpExitCodes {
		text := strings.ToUpper(exit.text[:1]) + exit.text[1:]
		codes = append(codes, []string{code(strconv.Itoa(exit.code)), text})
	}
	const page = "reference/cli.md"
	checkGeneratedBlock(t, page, "commands", testenv.MarkdownTable([]string{"Command", "Purpose"}, commands))
	checkGeneratedBlock(t, page, "global-flags", testenv.MarkdownTable([]string{"Flag", "Effect"}, flags))
	checkGeneratedBlock(t, page, "exit-codes", testenv.MarkdownTable([]string{"Code", "Meaning"}, codes))
}

// runCases matches the command names of the switch in Runner.Run.
var runCases = regexp.MustCompile(`(?m)^\tcase ("[^:]*):$`)

// TestDocsHelpIsComplete fails on a registered command that help does not list.
// Resources have their own generated list.
func TestDocsHelpIsComplete(t *testing.T) {
	var listed []string
	for _, command := range helpCommands {
		listed = append(listed, strings.Split(command.name, ", ")...)
	}
	root, err := os.ReadFile("root.go")
	if err != nil {
		t.Fatal(err)
	}
	names := slices.Collect(maps.Keys(commandSpecs))
	for _, match := range runCases.FindAllStringSubmatch(string(root), -1) {
		for _, name := range strings.Split(match[1], ", ") {
			if name = strings.Trim(name, `"`); name != "help" && !strings.HasPrefix(name, "-") {
				names = append(names, name)
			}
		}
	}
	for _, name := range names {
		if name == "http" {
			name = "http request"
		}
		if !slices.Contains(listed, name) {
			t.Errorf("command %q is missing from helpCommands", name)
		}
	}
}

func TestDocsGlobalFlagsParse(t *testing.T) {
	for _, global := range helpGlobalFlags {
		name, _, takesValue := strings.Cut(global.name, " ")
		args := []string{name}
		if takesValue {
			args = append(args, "1s")
		}
		if _, _, err := (&Runner{ErrOut: io.Discard}).parseGlobals(args); err != nil {
			t.Errorf("help lists %s: %v", name, err)
		}
	}
}

func mark(supported bool) string {
	if supported {
		return "Yes"
	}
	return "No"
}

func TestDocsAgents(t *testing.T) {
	project := config.Project{ID: "id"}
	var commands, compatibility, projects [][]string
	for _, id := range harness.IDs() {
		agent, _ := harness.Get(id)
		names := strings.Join(append([]string{id}, harness.Aliases(id)...), ", ")
		commands = append(commands, []string{agent.Label, code(names)})
		compatibility = append(compatibility, []string{
			agent.Label,
			mark(agent.AgentTokenEnv != ""),
			mark(agent.APIKeyEnv != ""),
			mark(agent.UsesCredentialCommand()),
			mark(agent.SupportsConfigure()),
		})
		projects = append(projects, []string{
			agent.Label,
			mark(harness.ValidateProject(id, project) == nil),
		})
	}
	checkGeneratedBlock(t, "guides/coding-agents.md", "agents", testenv.MarkdownTable([]string{"Agent", "Commands"}, commands))
	compatibility = append(compatibility, vscodeCompatibility())
	checkGeneratedBlock(t, "guides/coding-agents.md", "agent-compatibility", testenv.MarkdownTable(
		[]string{"Agent", "One-off + SSO", "One-off + virtual key", "`configure` + SSO", "`configure` + virtual key"}, compatibility))
	checkGeneratedBlock(t, "guides/projects.md", "agent-projects",
		testenv.MarkdownTable([]string{"Agent", "Project selection"}, projects))
}

// vscodeCompatibility is the row of VS Code, which is not a harness: it cannot
// be launched, and configure writes no credential.
func vscodeCompatibility() []string {
	accepted := configureCredentialRequirements([]string{vscodeAgent})
	sso := mark(accepted&credentialAgentToken != 0)
	if sso == "Yes" {
		sso += ", then paste a virtual key in VS Code"
	}
	return []string{vscodeLabel, "—", "—", sso, mark(accepted&credentialVirtualKey != 0)}
}

const vscodeLabel = "VS Code (Copilot Chat)"

func TestDocsClaudeRoles(t *testing.T) {
	var inherited []string
	for _, role := range harness.ClaudeRoleValues("a-model", nil) {
		if role.Inherited {
			inherited = append(inherited, role.Name)
		}
	}
	checkGeneratedBlock(t, "guides/coding-agents.md", "claude-roles",
		"Each context can assign models to Claude Code roles: "+code(strings.Join(harness.ClaudeRoles(), ", "))+
			".\nUnset "+code(strings.Join(inherited, ", "))+" use the main model.\n")
}

// TestDocsSessionRefresh lists how the SSO token of a running agent is renewed.
func TestDocsSessionRefresh(t *testing.T) {
	var helper, fixed []string
	for _, id := range harness.IDs() {
		switch agent, _ := harness.Get(id); {
		case agent.AgentTokenEnv == "":
		case agent.CredentialCommand, agent.AuthCommandEnv != "":
			helper = append(helper, agent.Label)
		default:
			fixed = append(fixed, agent.Label)
		}
	}
	checkGeneratedBlock(t, "guides/enterprise-sso.md", "session-refresh",
		"- **"+strings.Join(helper, ", ")+":** a token helper prints a current token, refreshing it if needed.\n"+
			"- **"+strings.Join(fixed, ", ")+":** the token is fixed for the process; restart after expiry.\n")
}

// overrideVariables are the variables that may move a file configure writes.
var overrideVariables = []string{
	"CODEX_HOME", "COPILOT_HOME", "COPILOT_PROVIDERS_CONFIG", "OPENCODE_CONFIG",
	"PI_CODING_AGENT_DIR", "XDG_CONFIG_HOME", "ZDOTDIR",
}

// TestDocsAgentFiles lists the files configure writes, and the variables that
// move them, as NativeConfigPaths resolves them under an empty home.
func TestDocsAgentFiles(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the documented paths are the Unix ones")
	}
	home := emptyHome(t)
	var rows [][]string
	for _, id := range harness.IDs() {
		if agent, _ := harness.Get(id); agent.SupportsConfigure() {
			rows = append(rows, []string{agent.Label, configFiles(t, home, id), movedBy(t, id)})
		}
	}
	// os.UserConfigDir reads XDG_CONFIG_HOME on Linux only, so no run elsewhere sees it.
	rows = append(rows, []string{vscodeLabel, vscodeConfigFile(t), code("XDG_CONFIG_HOME") + " (Linux)"})
	checkGeneratedBlock(t, "guides/coding-agents.md", "agent-files",
		testenv.MarkdownTable([]string{"Agent", "Files written by `configure`", "Moved by"}, rows))
}

// emptyHome makes an empty home the caller's, with no variable that moves files.
func emptyHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	testenv.SetHome(t, home)
	for _, name := range overrideVariables {
		t.Setenv(name, "")
	}
	return home
}

// configFiles lists the files of an agent for a table.
func configFiles(t *testing.T, home, id string) string {
	t.Helper()
	var files []string
	for _, name := range configFileNames(t, home, id) {
		if strings.HasPrefix(name, "~") {
			name = code(name)
		}
		files = append(files, name)
	}
	return strings.Join(files, ", ")
}

// configFileNames names the files of an agent relative to home.
func configFileNames(t *testing.T, home, id string) []string {
	t.Helper()
	t.Setenv("SHELL", "/bin/bash")
	var files []string
	for _, path := range configPaths(t, id) {
		if filepath.Base(path) == ".bashrc" {
			files = append(files, "shell startup file")
			continue
		}
		relative, err := filepath.Rel(home, path)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, "~/"+filepath.ToSlash(relative))
	}
	return files
}

// movedBy names the override variables that change the files of an agent.
func movedBy(t *testing.T, id string) string {
	t.Helper()
	t.Setenv("SHELL", "/bin/zsh") // ZDOTDIR moves the Zsh startup file only
	unset := configPaths(t, id)
	var names []string
	for _, name := range overrideVariables {
		t.Setenv(name, filepath.Join(t.TempDir(), "moved"))
		if !slices.Equal(unset, configPaths(t, id)) {
			names = append(names, code(name))
		}
		t.Setenv(name, "")
	}
	if len(names) == 0 {
		return "—"
	}
	return strings.Join(names, ", ")
}

// vscodeConfigFile names the VS Code file, whose directory differs by OS.
func vscodeConfigFile(t *testing.T) string {
	t.Helper()
	dir, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	relative, err := filepath.Rel(dir, configPaths(t, vscodeAgent)[0])
	if err != nil {
		t.Fatal(err)
	}
	return code(filepath.ToSlash(relative)) + " in the user configuration directory"
}

func configPaths(t *testing.T, id string) []string {
	t.Helper()
	paths, err := nativeConfigPaths(id)
	if err != nil {
		t.Fatal(err)
	}
	return paths
}

func TestDocsVSCodeKeySteps(t *testing.T) {
	quoted := regexp.MustCompile(`'([^']+)'`)
	var steps strings.Builder
	for i, action := range vscodeKeyActions {
		action = quoted.ReplaceAllString(action, "**$1**")
		fmt.Fprintf(&steps, "%d. %s%s.\n", i+1, strings.ToUpper(action[:1]), action[1:])
	}
	checkGeneratedBlock(t, "guides/vscode.md", "vscode-key-steps", steps.String())
}

// TestDocsManagedSettings keeps the indentation of the list item around the table.
func TestDocsManagedSettings(t *testing.T) {
	var rows [][]string
	for _, system := range []struct{ label, goos string }{{"macOS", "darwin"}, {"Linux, WSL", "linux"}, {"Windows", "windows"}} {
		rows = append(rows, []string{system.label, code(claudeManagedSettingsPath(system.goos))})
	}
	table := testenv.MarkdownTable([]string{"OS", "Managed settings file"}, rows)
	checkGeneratedBlock(t, "guides/models-and-pricing.md", "managed-settings",
		"  "+strings.ReplaceAll(strings.TrimSuffix(table, "\n"), "\n", "\n  ")+"\n  ")
}

// TestDocsResources splits the registry by edition: the description of an
// Enterprise resource says so.
func TestDocsResources(t *testing.T) {
	var open, enterprise []string
	for _, name := range slices.Sorted(maps.Keys(resourceRegistry)) {
		if strings.Contains(resourceRegistry[name].Description, "Enterprise") {
			enterprise = append(enterprise, code(name))
		} else {
			open = append(open, code(name))
		}
	}
	checkGeneratedBlock(t, "guides/management.md", "resources",
		"- **OSS:** "+strings.Join(open, ", ")+"\n- **Enterprise:** "+strings.Join(enterprise, ", ")+"\n")
}

func TestDocsEnvironmentVariables(t *testing.T) {
	var rows [][]string
	for _, variable := range envvar.All {
		if !variable.Internal {
			rows = append(rows, []string{code(variable.Name), variable.Description})
		}
	}
	checkGeneratedBlock(t, "guides/contexts.md", "environment", testenv.MarkdownTable([]string{"Variable", "Value"}, rows))
}

func TestDocsLauncherFlags(t *testing.T) {
	var rows [][]string
	values := map[string]string{"config": "PATH", "worktree": "NAME"}
	var options app.Options
	launcherFlags(&options).VisitAll(func(f *flag.Flag) {
		name := strings.TrimSpace("--" + f.Name + " " + values[f.Name])
		usage := f.Usage
		rows = append(rows, []string{code(name), strings.ToUpper(usage[:1]) + usage[1:]})
	})
	checkGeneratedBlock(t, "start/launcher.md", "launcher-flags", testenv.MarkdownTable([]string{"Flag", "Effect"}, rows))
}

// TestDocsArchitecture generates the facts that only ARCHITECTURE.md states.
func TestDocsArchitecture(t *testing.T) {
	var internal, kinds []string
	for _, variable := range envvar.All {
		if variable.Internal {
			internal = append(internal, code(variable.Name))
		}
	}
	for _, kind := range secrets.Kinds() {
		kinds = append(kinds, code(string(kind)))
	}
	const page = "../../docs/ARCHITECTURE.md"
	for name, want := range map[string]string{
		"internal-env": "- **Internal env**: " + strings.Join(internal, ", ") + ".\n",
		"keyring": "- **Keyring**: service " + code(secrets.Service) + ", account `profile:<context-id>:<kind>`; kinds " +
			strings.Join(kinds, ", ") + ".\n",
	} {
		testenv.CheckGenerated(t, page, name, want, *updateGolden)
	}
}
