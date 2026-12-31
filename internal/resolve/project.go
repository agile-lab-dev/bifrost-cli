package resolve

import "github.com/maximhq/bifrost/cli/internal/config"

// ProjectChoice is the project of an agent launch. Source names the flag or
// file that selects it, and is empty without a project.
type ProjectChoice struct {
	Project  config.Project
	Source   string
	Warnings []string
}

// Project returns the project of the flags, else of the project file at root,
// the root of the git checkout, or "" outside one. A flag leaves the file unread.
func Project(flags config.Project, root string) (ProjectChoice, error) {
	switch {
	case flags.ID != "":
		return ProjectChoice{Project: flags, Source: "--project-id"}, nil
	case flags.Name != "":
		return ProjectChoice{Project: flags, Source: "--project-name"}, nil
	}
	project, warnings, err := config.LoadProjectFile(root)
	if err != nil || project == (config.Project{}) {
		return ProjectChoice{Warnings: warnings}, err
	}
	return ProjectChoice{Project: project, Source: config.ProjectFileName, Warnings: warnings}, nil
}
