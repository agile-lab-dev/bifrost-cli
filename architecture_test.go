package main

import (
	"errors"
	"go/build"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"unicode"
)

const modulePath = "github.com/maximhq/bifrost/cli"

// TestArchitectureDependencies holds the internal imports of every supported OS
// to the graph in docs/ARCHITECTURE.md. It reads the sources in this process:
// the test cache cannot see what 'go list' reads.
func TestArchitectureDependencies(t *testing.T) {
	documented := documentedDependencies(t)
	actual := actualDependencies(t)
	for name, imports := range actual {
		allowed, ok := documented[name]
		if !ok {
			t.Errorf("package %s is missing from docs/ARCHITECTURE.md § Dependencies", name)
			continue
		}
		for imported := range imports {
			if !allowed[imported] {
				t.Errorf("%s imports %s, which docs/ARCHITECTURE.md does not allow", name, imported)
			}
		}
	}
	for name, allowed := range documented {
		imports, ok := actual[name]
		if !ok {
			t.Errorf("docs/ARCHITECTURE.md lists %s, which is not a package", name)
			continue
		}
		for imported := range allowed {
			if !imports[imported] {
				t.Errorf("docs/ARCHITECTURE.md says %s imports %s, but it does not", name, imported)
			}
		}
	}
}

// documentedDependencies reads the "A -> B" block of § Dependencies and the
// sentence naming the packages that import no internal package.
func documentedDependencies(t *testing.T) map[string]map[string]bool {
	t.Helper()
	body, err := os.ReadFile("docs/ARCHITECTURE.md")
	if err != nil {
		t.Fatal(err)
	}
	_, section, _ := strings.Cut(string(body), "\n## Dependencies")
	section, _, _ = strings.Cut(section, "\n## ")
	parts := strings.Split(section, "```")
	if len(parts) != 3 {
		t.Fatal("docs/ARCHITECTURE.md: § Dependencies needs exactly one code block")
	}
	isolated, _, ok := strings.Cut(parts[2], "import no internal package")
	if !ok {
		t.Fatal("docs/ARCHITECTURE.md: § Dependencies does not say which packages import no internal package")
	}
	documented := map[string]map[string]bool{}
	for _, match := range regexp.MustCompile("`([^`]+)`").FindAllStringSubmatch(isolated, -1) {
		documented[match[1]] = map[string]bool{}
	}
	current := ""
	for _, line := range strings.Split(parts[1], "\n") {
		if name, imports, ok := strings.Cut(line, "->"); ok {
			current, line = strings.TrimSpace(name), imports
			documented[current] = map[string]bool{}
		}
		for _, imported := range strings.FieldsFunc(line, func(r rune) bool { return r == ',' || unicode.IsSpace(r) }) {
			documented[current][imported] = true
		}
	}
	return documented
}

// actualDependencies returns the internal imports of each package's non-test
// files, over the three supported OSes.
func actualDependencies(t *testing.T) map[string]map[string]bool {
	t.Helper()
	actual := map[string]map[string]bool{}
	for _, dir := range sourceDirs(t) {
		for _, goos := range []string{"linux", "darwin", "windows"} {
			platform := build.Default
			platform.GOOS = goos
			pkg, err := platform.ImportDir(dir, 0)
			var noGo *build.NoGoError
			if errors.As(err, &noGo) {
				continue
			}
			if err != nil {
				t.Fatal(err)
			}
			name := packageName(filepath.ToSlash(dir))
			if actual[name] == nil {
				actual[name] = map[string]bool{}
			}
			for _, imported := range pkg.Imports {
				if path, ok := strings.CutPrefix(imported, modulePath+"/"); ok {
					actual[name][packageName(path)] = true
				}
			}
		}
	}
	return actual
}

// packageName is the name docs/ARCHITECTURE.md gives the package in dir.
func packageName(dir string) string {
	if dir == "." {
		return "main"
	}
	return strings.TrimPrefix(dir, "internal/")
}

// sourceDirs lists the directories of the module that hold Go files.
func sourceDirs(t *testing.T) []string {
	t.Helper()
	var dirs []string
	err := filepath.WalkDir(".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.IsDir() {
			return err
		}
		name := entry.Name()
		if path != "." && (strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") || name == "testdata") {
			return filepath.SkipDir
		}
		sources, err := filepath.Glob(filepath.Join(path, "*.go"))
		if len(sources) > 0 {
			dirs = append(dirs, path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return dirs
}
