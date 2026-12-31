package resolve

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/maximhq/bifrost/cli/internal/config"
)

func TestProjectPrecedence(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, config.ProjectFileName), []byte("project-name: from-file\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, test := range map[string]struct {
		flags  config.Project
		root   string
		want   config.Project
		source string
	}{
		"the ID flag beats the file":   {config.Project{ID: "f"}, root, config.Project{ID: "f"}, "--project-id"},
		"the name flag beats the file": {config.Project{Name: "f"}, root, config.Project{Name: "f"}, "--project-name"},
		"the file without a flag":      {config.Project{}, root, config.Project{Name: "from-file"}, config.ProjectFileName},
		"neither":                      {config.Project{}, t.TempDir(), config.Project{}, ""},
	} {
		got, err := Project(test.flags, test.root)

		if err != nil || got.Project != test.want || got.Source != test.source {
			t.Errorf("%s: got %+v, err %v", name, got, err)
		}
	}
}

// A flag overrides the file, so a broken one does not stop the launch.
func TestAProjectFlagSkipsABrokenFile(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, config.ProjectFileName), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := Project(config.Project{ID: "f"}, root); err != nil {
		t.Errorf("err = %v", err)
	}
	if _, err := Project(config.Project{}, root); err == nil {
		t.Error("the broken file was accepted without a flag")
	}
}
