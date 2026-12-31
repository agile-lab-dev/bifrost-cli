package config

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"go.yaml.in/yaml/v3"
)

// ProjectFileName is the committed file that names a repository's project.
const ProjectFileName = ".bifrost.yaml"

// projectFileLimit caps what is read from a cloned repository.
const projectFileLimit = 4 << 10

// LoadProjectFile reads the project file at root, with a warning for each
// unknown key. An empty root or a missing file selects no project. The file
// selects a project only: a cloned repository must not redirect a token.
func LoadProjectFile(root string) (Project, []string, error) {
	if root == "" {
		return Project{}, nil, nil
	}
	path := filepath.Join(root, ProjectFileName)
	project, warnings, err := readProjectFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Project{}, nil, nil
	}
	if err != nil {
		return Project{}, nil, fmt.Errorf("%s: %w", path, err)
	}
	return project, warnings, nil
}

// readProjectFile parses the project file at path.
func readProjectFile(path string) (Project, []string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return Project{}, nil, err
	}
	// A pipe would block the launch.
	if !info.Mode().IsRegular() {
		return Project{}, nil, errors.New("not a regular file")
	}
	file, err := os.Open(path)
	if err != nil {
		return Project{}, nil, err
	}
	defer func() { _ = file.Close() }()
	body, err := io.ReadAll(io.LimitReader(file, projectFileLimit+1))
	if err != nil {
		return Project{}, nil, err
	}
	if len(body) > projectFileLimit {
		return Project{}, nil, fmt.Errorf("larger than %d bytes", projectFileLimit)
	}
	var keys map[string]yaml.Node
	if err := yaml.Unmarshal(body, &keys); err != nil {
		return Project{}, nil, printable(err)
	}
	return parseProjectKeys(keys)
}

// printable replaces the control characters of a parser error, which quotes the
// file and is printed to a terminal.
func printable(err error) error {
	return errors.New(strings.Map(func(r rune) rune {
		if r != '\n' && unicode.IsControl(r) {
			return unicode.ReplacementChar
		}
		return r
	}, err.Error()))
}

// parseProjectKeys selects the project that the file's keys name.
func parseProjectKeys(keys map[string]yaml.Node) (Project, []string, error) {
	var project Project
	var warnings, unknown []string
	for key, node := range keys {
		var target *string
		switch key {
		case "project-id":
			target = &project.ID
		case "project-name":
			target = &project.Name
		default:
			unknown = append(unknown, key)
			continue
		}
		if node.Kind != yaml.ScalarNode || node.Tag == "!!null" || strings.TrimSpace(node.Value) == "" {
			return Project{}, nil, fmt.Errorf("%s needs a value", key)
		}
		*target = node.Value
	}
	if project.ID != "" && project.Name != "" {
		return Project{}, nil, errors.New("use only one of project-id or project-name")
	}
	slices.Sort(unknown)
	for _, key := range unknown {
		warnings = append(warnings, fmt.Sprintf("%s: unknown key %q", ProjectFileName, key))
	}
	// Validate lets C1 controls through, and the value is printed to a terminal.
	if strings.ContainsFunc(project.ID+project.Name, unicode.IsControl) {
		return Project{}, nil, errors.New("project selection must not contain control characters")
	}
	return project, warnings, project.Validate()
}
