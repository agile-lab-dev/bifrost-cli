package command

import (
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/maximhq/bifrost/cli/internal/config"
	"github.com/maximhq/bifrost/cli/internal/envvar"
	"github.com/maximhq/bifrost/cli/internal/harness"
)

const docsRoot = "../../website/src/content/docs/"

// checkGeneratedBlock keeps the text between the markers of name in step with
// want. 'go test ./internal/command -run Docs -update' rewrites it.
func checkGeneratedBlock(t *testing.T, page, name, want string) {
	t.Helper()
	body, err := os.ReadFile(docsRoot + page)
	if err != nil {
		t.Fatal(err)
	}
	begin, end := "<!-- generated:"+name+" -->\n", "<!-- /generated -->"
	before, rest, found := strings.Cut(string(body), begin)
	got, after, closed := strings.Cut(rest, end)
	if !found || !closed {
		t.Fatalf("%s has no %q block", page, name)
	}
	if got == want {
		return
	}
	if !*updateGolden {
		t.Errorf("%s: block %q is stale; run 'go test ./internal/command -run Docs -update'", page, name)
		return
	}
	if err := os.WriteFile(docsRoot+page, []byte(before+begin+want+end+after), 0o644); err != nil {
		t.Fatal(err)
	}
}

// markdownTable renders a header and its rows.
func markdownTable(header []string, rows [][]string) string {
	var table strings.Builder
	line := func(cells []string) { table.WriteString("| " + strings.Join(cells, " | ") + " |\n") }
	line(header)
	table.WriteString(strings.Repeat("|---", len(header)) + "|\n")
	for _, row := range rows {
		line(row)
	}
	return table.String()
}

// code wraps each of a comma-separated list of names in backticks.
func code(names string) string {
	return "`" + strings.ReplaceAll(names, ", ", "`, `") + "`"
}

func TestDocsCLIReference(t *testing.T) {
	var commands, flags, codes [][]string
	for _, command := range helpCommands {
		commands = append(commands, []string{code(command.name), command.text})
	}
	for _, global := range helpGlobalFlags {
		flags = append(flags, []string{code(global.name), global.text})
	}
	for _, exit := range helpExitCodes {
		text := strings.ToUpper(exit.text[:1]) + exit.text[1:]
		codes = append(codes, []string{code(strconv.Itoa(exit.code)), text})
	}
	const page = "reference/cli.md"
	checkGeneratedBlock(t, page, "commands", markdownTable([]string{"Command", "Purpose"}, commands))
	checkGeneratedBlock(t, page, "global-flags", markdownTable([]string{"Flag", "Effect"}, flags))
	checkGeneratedBlock(t, page, "exit-codes", markdownTable([]string{"Code", "Meaning"}, codes))
}

// TestDocsHelpIsComplete fails on a registered command that help does not list.
// Resources have their own generated list.
func TestDocsHelpIsComplete(t *testing.T) {
	var listed []string
	for _, command := range helpCommands {
		listed = append(listed, strings.Split(command.name, ", ")...)
	}
	for name := range commandSpecs {
		if name == "http" {
			name = "http request"
		}
		if !slices.Contains(listed, name) {
			t.Errorf("command %q is missing from helpCommands", name)
		}
	}
}

func TestDocsGlobalFlagsMatchParser(t *testing.T) {
	var listed, parsed []string
	for _, global := range helpGlobalFlags {
		name, _, _ := strings.Cut(global.name, " ")
		listed = append(listed, name)
	}
	for name := range globalValueFlags {
		parsed = append(parsed, name)
	}
	for name := range globalBoolFlags {
		parsed = append(parsed, name)
	}
	slices.Sort(listed)
	slices.Sort(parsed)
	if !slices.Equal(listed, parsed) {
		t.Errorf("help lists %v, the parser accepts %v", listed, parsed)
	}
}

func TestDocsAgents(t *testing.T) {
	mark := func(supported bool) string {
		if supported {
			return "Yes"
		}
		return "No"
	}
	project := config.Project{ID: "id"}
	var commands, credentials, projects [][]string
	for _, id := range harness.IDs() {
		agent, _ := harness.Get(id)
		names := strings.Join(append([]string{id}, harness.Aliases(id)...), ", ")
		commands = append(commands, []string{agent.Label, code(names)})
		credentials = append(credentials, []string{agent.Label, mark(agent.AgentTokenEnv != ""), mark(agent.APIKeyEnv != "")})
		projects = append(projects, []string{
			agent.Label,
			mark(harness.ValidateProject(id, project, false) == nil),
			mark(harness.ValidateProject(id, project, true) == nil),
		})
	}
	checkGeneratedBlock(t, "guides/coding-agents.md", "agents", markdownTable([]string{"Agent", "Commands"}, commands))
	checkGeneratedBlock(t, "guides/enterprise-sso.md", "agent-credentials",
		markdownTable([]string{"Agent", "Enterprise agent token", "Virtual key"}, credentials))
	checkGeneratedBlock(t, "guides/projects.md", "agent-projects",
		markdownTable([]string{"Agent", "Project launch", "Project `configure`"}, projects))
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
	checkGeneratedBlock(t, "guides/contexts.md", "environment", markdownTable([]string{"Variable", "Value"}, rows))
}
