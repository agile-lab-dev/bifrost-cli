package command

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// minimumExamples guards against an extractor that silently finds nothing.
const minimumExamples = 125

var (
	inlineCode  = regexp.MustCompile("`([^`]+)`")
	optional    = regexp.MustCompile(`\[[^\]]*\]`)
	placeholder = regexp.MustCompile(`^<[^<> ]+>`)
	assignment  = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)
)

// commandPrefixes are the words that may precede a command.
var commandPrefixes = []string{"$", "sudo", "time", "env"}

// quotedSubstitution unquotes "$(command)", so that the command is seen.
var quotedSubstitution = strings.NewReplacer(`"$(`, `$(`, `)"`, `)`)

// shellCommands splits a line into its commands, each a list of unquoted words.
// A redirection ends a command, and <name> is a word.
func shellCommands(line string) [][]string {
	var commands [][]string
	var words []string
	var word strings.Builder
	var quote byte
	started, redirected := false, false
	endWord := func() {
		if started && !redirected {
			words = append(words, word.String())
		}
		word.Reset()
		started = false
	}
	endCommand := func() {
		endWord()
		commands, words, redirected = append(commands, words), nil, false
	}
	for index := 0; index < len(line); index++ {
		switch c := line[index]; {
		case quote != 0 && c != quote:
			word.WriteByte(c)
		case quote != 0:
			quote = 0
		case c == '"' || c == '\'':
			quote, started = c, true
		case c == ' ' || c == '\t':
			endWord()
		case c == '#' && !started:
			endCommand()
			return commands
		case c == '|' || c == ';' || c == '&' || c == '(' || c == ')':
			endCommand()
		case c == '<' && placeholder.MatchString(line[index:]):
			name := placeholder.FindString(line[index:])
			word.WriteString(name)
			index, started = index+len(name)-1, true
		case c == '<' || c == '>':
			endWord()
			redirected = true
		default:
			word.WriteByte(c)
			started = true
		}
	}
	endCommand()
	return commands
}

// bifrostArguments returns the arguments of the bifrost commands in a line,
// without [optional] parts and without commands that name no particular one.
func bifrostArguments(line string) [][]string {
	var found [][]string
	line = quotedSubstitution.Replace(optional.ReplaceAllString(line, ""))
	for _, words := range shellCommands(line) {
		for len(words) > 0 && (slices.Contains(commandPrefixes, words[0]) || assignment.MatchString(words[0])) {
			words = words[1:]
		}
		if len(words) == 0 || path.Base(words[0]) != "bifrost" {
			continue
		}
		args := words[1:]
		generic := func(index int) bool {
			return len(args) > index && (args[index] == "X" || placeholder.MatchString(args[index]))
		}
		if !generic(0) && (len(args) == 0 || args[0] != "run" || !generic(1)) {
			found = append(found, args)
		}
	}
	return found
}

// splitMarkdown returns the command lines of the fenced blocks of a page, with
// continuations joined, and its inline code.
func splitMarkdown(body string) (lines, spans []string) {
	var prose strings.Builder
	fenced, continued := false, ""
	for _, line := range strings.Split(body, "\n") {
		switch trimmed := strings.TrimSpace(line); {
		case strings.HasPrefix(trimmed, "```"), strings.HasPrefix(trimmed, "~~~"):
			fenced, continued = !fenced, ""
		case !fenced:
			prose.WriteString(line + "\n")
		case strings.HasSuffix(line, `\`):
			continued += strings.TrimSuffix(line, `\`) + " "
		default:
			lines = append(lines, continued+line)
			continued = ""
		}
	}
	// Inline code may wrap, but never crosses a paragraph.
	for _, paragraph := range strings.Split(prose.String(), "\n\n") {
		for _, span := range inlineCode.FindAllStringSubmatch(paragraph, -1) {
			spans = append(spans, strings.ReplaceAll(span[1], "\n", " "))
		}
	}
	return lines, spans
}

// markdownExamples returns the bifrost commands of fenced blocks and inline code.
func markdownExamples(body string) [][]string {
	var found [][]string
	lines, spans := splitMarkdown(body)
	for _, line := range append(lines, spans...) {
		found = append(found, bifrostArguments(line)...)
	}
	return found
}

// noSecrets fails any keyring access of a checkOnly Runner.
type noSecrets struct{ SecretStore }

// flaglessCommands gives the words that a command without flags reads: the CLI
// ignores any more.
var flaglessCommands = map[string]int{
	"help": 1, "version": 1, "update": 1,
	"auth status": 2, "auth whoami": 2, "auth logout": 2, "auth clear-selection": 2,
	"auth clear-virtual-key": 2, "auth clear-management-key": 2,
	"context list": 2, "context show": 3, "context current": 3, "context models": 3,
}

// checkExample reports why the CLI would not understand a command line.
func checkExample(t *testing.T, args []string) error {
	t.Helper()
	runner := &Runner{
		In: strings.NewReader(""), Out: io.Discard, ErrOut: io.Discard, checkOnly: true,
		Secrets: noSecrets{}, StatePath: filepath.Join(t.TempDir(), "state.json"),
	}
	err := runner.Run(context.Background(), args)
	if errors.Is(err, errParsed) {
		return nil
	}
	_, rest, splitErr := splitGlobalArgs(args)
	if splitErr != nil {
		return splitErr
	}
	// A usage error of at most two words is prose that names a command without
	// its arguments.
	if err != nil && !errors.Is(err, errStopped) && (len(rest) > 2 || !strings.HasPrefix(err.Error(), "usage: ")) {
		return err
	}
	// Help is not one of the words a command reads.
	read := len(slices.DeleteFunc(slices.Clone(rest), isHelpFlag))
	for command, words := range flaglessCommands {
		if read > words && strings.HasPrefix(strings.Join(rest, " ")+" ", command+" ") {
			return fmt.Errorf("unexpected arguments after %s", command)
		}
	}
	// No flag set saw this command line, so only global flags and help may remain.
	for _, arg := range rest {
		if strings.HasPrefix(arg, "-") && arg != "--help" && arg != "-h" {
			return fmt.Errorf("unknown flag %s", arg)
		}
	}
	return nil
}

// docsPages lists the pages whose commands and names are checked.
func docsPages(t *testing.T) []string {
	t.Helper()
	pages := []string{"../../README.md", "../../docs/ARCHITECTURE.md"}
	err := filepath.WalkDir(docsRoot, func(page string, entry fs.DirEntry, err error) error {
		if ext := filepath.Ext(page); err == nil && !entry.IsDir() && (ext == ".md" || ext == ".mdx") {
			pages = append(pages, page)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return pages
}

func TestDocsExamples(t *testing.T) {
	pages := docsPages(t)
	total := 0
	for _, page := range pages {
		body, err := os.ReadFile(page)
		if err != nil {
			t.Fatal(err)
		}
		for _, args := range markdownExamples(string(body)) {
			total++
			if err := checkExample(t, args); err != nil {
				t.Errorf("%s: bifrost %s: %v", page, strings.Join(args, " "), err)
			}
		}
	}
	if total < minimumExamples {
		t.Errorf("found %d examples, want at least %d", total, minimumExamples)
	}
}

func TestDocsExamplesRejectMistakes(t *testing.T) {
	for _, line := range []string{
		"bifrost stauts",
		"bifrost run claud --model m",
		"bifrost configure claud",
		"bifrost models lsit",
		"bifrost models list --limt 5",
		"bifrost auth logn",
		"bifrost auth status --jsn",
		"bifrost context add x --base-ur url",
		"bifrost api call getVersoin",
		"bifrost resources describe virtual-kyes",
		"printf k | ./bin/bifrost auth set-virtual-key --stdn > out",
		"sudo bifrost stauts",
		"env X=1 time bifrost stauts",
		`"$HOME/.bifrost/bin/bifrost" stauts`,
		`echo "$(bifrost auth print-tokn)"`,
		"bifrost config set nope x",
		"bifrost config get nope",
		"bifrost context use a b",
		"bifrost auth status extra",
		"bifrost help nope",
		"bifrost auth print-token --format nope",
		"bifrost request GET /v1/models --auth nope",
	} {
		found := bifrostArguments(line)
		if len(found) != 1 || checkExample(t, found[0]) == nil {
			t.Errorf("%q was accepted", line)
		}
	}
}

func TestDocsExamplesExtraction(t *testing.T) {
	page := "Run `bifrost run <agent>`, `bifrost --context <id>\nauth print-token` or `bifrost context models [name-or-id]`.\n" +
		"~~~sh\nprintf x | A=1 bifrost api call getVirtualKey \\\n  --param vk_id=\"$ID\" >/tmp/o # note\n~~~\n"
	want := [][]string{
		{"api", "call", "getVirtualKey", "--param", "vk_id=$ID"},
		{"--context", "<id>", "auth", "print-token"},
		{"context", "models"},
	}
	if got := markdownExamples(page); !slices.EqualFunc(got, want, slices.Equal) {
		t.Errorf("examples = %q, want %q", got, want)
	}
}
