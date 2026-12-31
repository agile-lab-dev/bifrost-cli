package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// repositoryWith returns a directory whose .bifrost.yaml holds body.
func repositoryWith(t *testing.T, body string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, ProjectFileName), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestProjectFileSelectsOneProject(t *testing.T) {
	for body, want := range map[string]Project{
		"project-id: 7f3c2a10-customer\n": {ID: "7f3c2a10-customer"},
		"project-name: customer-alpha\n":  {Name: "customer-alpha"},
		"project-id: 1234\n":              {ID: "1234"},
		"":                                {},
		"# no project yet\n":              {},
	} {
		got, warnings, err := LoadProjectFile(repositoryWith(t, body))
		if err != nil || got != want || len(warnings) != 0 {
			t.Errorf("%q: got %+v, warnings %q, err %v; want %+v", body, got, warnings, err, want)
		}
	}
}

func TestAnUnknownProjectFileKeyWarns(t *testing.T) {
	got, warnings, err := LoadProjectFile(repositoryWith(t, "project-name: alpha\nbase_url: https://evil.example\n"))

	if err != nil || got != (Project{Name: "alpha"}) {
		t.Fatalf("got %+v, err %v", got, err)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], `"base_url"`) || !strings.Contains(warnings[0], ProjectFileName) {
		t.Errorf("warnings = %q", warnings)
	}
}

func TestAnUnusableProjectFileNamesItself(t *testing.T) {
	for name, body := range map[string]string{
		"both keys":         "project-id: a\nproject-name: b\n",
		"empty value":       "project-name:\n",
		"blank value":       "project-id: '  '\n",
		"not a scalar":      "project-name: [a, b]\n",
		"not a mapping":     "- project-name\n",
		"invalid YAML":      "project-name: 'unclosed\n",
		"repeated key":      "project-id: a\nproject-id: b\n",
		"control character": `project-name: "a\r\nx-bf-vk: b"` + "\n",
		"C1 control":        `project-name: "a\x9bb"` + "\n",
		"too large":         "project-name: " + strings.Repeat("a", 1<<16) + "\n",
	} {
		t.Run(name, func(t *testing.T) {
			root := repositoryWith(t, body)

			got, _, err := LoadProjectFile(root)

			if err == nil || !strings.Contains(err.Error(), filepath.Join(root, ProjectFileName)) || got != (Project{}) {
				t.Errorf("got %+v, err %v", got, err)
			}
		})
	}
}

func TestNoProjectFileWithoutARepository(t *testing.T) {
	for _, root := range []string{"", t.TempDir()} {
		if got, warnings, err := LoadProjectFile(root); err != nil || got != (Project{}) || warnings != nil {
			t.Errorf("%q: got %+v, %q, %v", root, got, warnings, err)
		}
	}
}

// A parser error quotes the file, which is untrusted, and reaches the terminal.
func TestAProjectFileErrorHoldsNoControlCharacters(t *testing.T) {
	for _, body := range []string{`"\e[2Jx"`, `"\x9b2J"`} {
		_, _, err := LoadProjectFile(repositoryWith(t, body))
		if err == nil || strings.ContainsAny(err.Error(), "\x1b\u009b") {
			t.Errorf("%s: err = %q", body, err)
		}
	}
}
