package envvar

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

var literal = regexp.MustCompile(`"(BIFROST_[A-Z_]+)"`)

// TestNamesAreDeclaredOnlyHere keeps every BIFROST_ variable in All.
func TestNamesAreDeclaredOnlyHere(t *testing.T) {
	var declared, listed []string
	for _, variable := range All {
		listed = append(listed, variable.Name)
	}
	err := filepath.WalkDir("../..", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		// Hidden directories hold no code of this module: .worktrees has whole checkouts.
		if name := entry.Name(); entry.IsDir() && (name == "node_modules" || name != ".." && strings.HasPrefix(name, ".")) {
			return filepath.SkipDir
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		body, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, match := range literal.FindAllStringSubmatch(string(body), -1) {
			if filepath.Base(filepath.Dir(path)) != "envvar" {
				t.Errorf("%s declares %s; use a constant of internal/envvar", path, match[1])
				continue
			}
			declared = append(declared, match[1])
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(declared)
	slices.Sort(listed)
	if !slices.Equal(declared, listed) {
		t.Errorf("constants %v, All lists %v", declared, listed)
	}
}
