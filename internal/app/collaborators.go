package app

import (
	"context"
	"io"

	"github.com/maximhq/bifrost/cli/internal/harness"
	"github.com/maximhq/bifrost/cli/internal/installer"
	"github.com/maximhq/bifrost/cli/internal/mcp"
	"github.com/maximhq/bifrost/cli/internal/runtime"
	"github.com/maximhq/bifrost/cli/internal/ui/tui"
	"github.com/maximhq/bifrost/cli/internal/update"
)

// collaborators are what Run drives: dialogs, agent processes and the
// updater. New wires the real ones; tests replace them.
type collaborators struct {
	runChooser     func(tui.ChooserConfig) (tui.ChooserResult, error)
	confirmInstall func(header, harnessLabel, command string) (bool, error)
	confirmUpdate  func(header, version string, in io.Reader, out io.Writer) (bool, error)
	runInteractive interactiveSessionRunner
	runTabbed      func(ctx context.Context, stdout, stderr io.Writer, version, updateVersion string, newTabFn runtime.NewTabFunc) error
	attachMCP      func(ctx context.Context, stdout, stderr io.Writer, h harness.Harness, baseURL, vk string)
	ensureNPM      func() error
	runInstall     func(ctx context.Context, stdout, stderr io.Writer, h harness.Harness) error
	checkUpdate    func(currentVersion, statePath string) <-chan *update.CheckResult
	selfUpdate     func(out io.Writer, currentVersion string) (bool, error)
	reexec         func(execPath string, args, env []string) error
}

func realCollaborators() collaborators {
	return collaborators{
		runChooser:     tui.RunChooser,
		confirmInstall: tui.RunConfirmInstall,
		confirmUpdate:  tui.RunConfirmUpdateIO,
		runInteractive: runtime.RunInteractive,
		runTabbed:      runtime.RunTabbed,
		attachMCP:      mcp.AttachBestEffort,
		ensureNPM:      installer.EnsureNPM,
		runInstall:     installer.RunInstall,
		checkUpdate:    update.CheckInBackground,
		selfUpdate:     update.RunSelfUpdate,
		reexec:         reexecSelf,
	}
}
