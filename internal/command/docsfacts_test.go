package command

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/maximhq/bifrost/cli/internal/browserauth"
	"github.com/maximhq/bifrost/cli/internal/envvar"
	"github.com/maximhq/bifrost/cli/internal/output"
	"github.com/maximhq/bifrost/cli/internal/secrets"
	"github.com/maximhq/bifrost/cli/internal/testenv"
	"github.com/maximhq/bifrost/cli/internal/update"
)

// TestDocsFacts checks hand-written text that repeats a Go constant.
func TestDocsFacts(t *testing.T) {
	numbers := strings.Fields("zero one two three four five six seven eight nine ten")
	installer := update.ReleasesURL + "/latest/download/install."
	for page, facts := range map[string][]string{
		docsRoot + "start/getting-started.md": {installer + "sh", installer + "ps1", "`~/.bifrost/bin`", "`BIFROST_VERSION`"},
		"../../scripts/install.sh":            {"dir=$HOME/.bifrost/bin", "${BIFROST_VERSION:-}"},
		"../../scripts/install.ps1":           {`'.bifrost\bin'`, "$env:BIFROST_VERSION"},
		docsRoot + "reference/cli.md": {
			fmt.Sprintf(`"Unavailable" (`+"`%d`"+`)`, ExitUnavailable),
			fmt.Sprintf("`status` and `auth status` exit `%d` when a check fails; `doctor` exits `%d`", ExitSuccess, ExitGeneral),
		},
		docsRoot + "guides/management.md": {"limited to " + strconv.Itoa(maxInputBytes>>20) + " MiB"},
		docsRoot + "guides/enterprise-sso.md": {
			"`" + secrets.AgentAccessTokenPrefix + "*`",
			"at most " + numbers[output.MaxTableColumns] + " columns",
			"public `" + browserauth.ClientID + "` OAuth client",
			browserauth.CallbackPath + "?code=",
			"`" + strings.Join(usageViews[:len(usageViews)-1], "`, `") + "`, and `" + usageViews[len(usageViews)-1] + "` views",
		},
		docsRoot + "reference/development.md":         {"Node " + astroNode(t) + " or later"},
		"../../agent-instructions/DOCS_GUIDELINES.md": {"`" + testenv.Regenerate + "`"},
		"../../website/astro.config.mjs":              {"site: 'https://agile-lab-dev.github.io'", "base: '/bifrost-cli'"},
		"../../docs/ARCHITECTURE.md": {
			"**Env set for harnesses**: `" + strings.Join([]string{
				envvar.Session, envvar.BaseURL, envvar.Context, envvar.StatePath, envvar.Model, envvar.ClaudeRoleEnv,
			}, "`, `") + "`",
		},
	} {
		testenv.CheckSays(t, page, facts...)
	}
}

// astroNode is the lowest Node version that the locked Astro runs on.
func astroNode(t *testing.T) string {
	t.Helper()
	body, err := os.ReadFile("../../website/package-lock.json")
	if err != nil {
		t.Fatal(err)
	}
	var lock struct {
		Packages map[string]struct {
			Engines struct{ Node string }
		}
	}
	if err := json.Unmarshal(body, &lock); err != nil {
		t.Fatal(err)
	}
	return strings.TrimPrefix(lock.Packages["node_modules/astro"].Engines.Node, ">=")
}

// goSource is the non-test Go code of the module.
func goSource(t *testing.T) string {
	t.Helper()
	var source strings.Builder
	err := filepath.WalkDir("..", func(file string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(file, ".go") || strings.HasSuffix(file, "_test.go") {
			return err
		}
		body, err := os.ReadFile(file)
		source.Write(body)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return source.String()
}

var (
	variableName = regexp.MustCompile(`BIFROST_[A-Z_]*[A-Z]`)
	flagName     = regexp.MustCompile(`(?:^|[ \[|(])--([a-z][a-z-]*)`)
	apiPath      = regexp.MustCompile(`/api/[A-Za-z0-9_{}/-]+`)
	headerName   = regexp.MustCompile(`(?i)\bx-(?:bf|bifrost|goog|api|cli)-[a-z-]*[a-z]`)
	// A flag is registered on a flag set, or passed by Bifrost to an agent.
	registeredFlag = regexp.MustCompile(`\.(?:String|Bool|Duration)?(?:Var)?\((?:[^,"()]+, )?"([a-z][a-z-]*)"|"--([a-z][a-z-]*)`)
)

// TestDocsInlineNames fails on a variable, flag, API path or header that a page
// names in inline code and the code does not have.
func TestDocsInlineNames(t *testing.T) {
	source := goSource(t)
	var flags, variables []string
	for _, match := range registeredFlag.FindAllStringSubmatch(source, -1) {
		flags = append(flags, match[1]+match[2])
	}
	for _, variable := range envvar.All {
		variables = append(variables, variable.Name)
	}
	var scripts []string
	for _, script := range []string{"../../scripts/install.sh", "../../scripts/install.ps1"} {
		body, err := os.ReadFile(script)
		if err != nil {
			t.Fatal(err)
		}
		scripts = append(scripts, string(body))
	}
	installerReads := func(name string) bool {
		return !slices.ContainsFunc(scripts, func(script string) bool { return !strings.Contains(script, name) })
	}
	for _, page := range docsPages(t) {
		body, err := os.ReadFile(page)
		if err != nil {
			t.Fatal(err)
		}
		_, spans := splitMarkdown(string(body))
		for _, span := range spans {
			for _, name := range variableName.FindAllString(span, -1) {
				if !slices.Contains(variables, name) && !installerReads(name) {
					t.Errorf("%s: unknown variable %s", page, name)
				}
			}
			for _, match := range flagName.FindAllStringSubmatch(span, -1) {
				if !slices.Contains(flags, match[1]) {
					t.Errorf("%s: unknown flag --%s", page, match[1])
				}
			}
			// A trailing slash is a prefix, as in /api/agent/*.
			for _, name := range apiPath.FindAllString(span, -1) {
				if !strings.HasSuffix(name, "/") {
					name += `"`
				}
				if !strings.Contains(source, `"`+name) {
					t.Errorf("%s: unknown API path in %q", page, span)
				}
			}
			for _, name := range headerName.FindAllString(span, -1) {
				if !strings.Contains(source, `"`+name+`"`) {
					t.Errorf("%s: unknown header %s", page, name)
				}
			}
		}
	}
}
