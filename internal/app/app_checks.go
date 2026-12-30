package app

import (
	"strings"
	"sync"

	"github.com/maximhq/bifrost/cli/internal/harness"
	"github.com/maximhq/bifrost/cli/internal/installer"
	"github.com/maximhq/bifrost/cli/internal/ui/tui"
)

// The chooser runs these checks while it is open. They may outlive it, so they
// share only the synchronized fields of launcher.

// harnessOptions lists the agents with the versions known so far.
func (l *launcher) harnessOptions() []tui.HarnessOption {
	var options []tui.HarnessOption
	for _, id := range harness.IDs() {
		h, _ := harness.Get(id)
		option := tui.HarnessOption{
			ID: h.ID, Label: h.Label, Installed: installer.IsInstalled(h), Version: harness.NotInstalled,
			SupportsModelOverride: h.RunArgsForMod != nil || h.ModelEnv != "" || h.PreLaunch != nil,
		}
		if option.Installed {
			version, _ := l.versions.Load(h.ID)
			option.Version, _ = version.(string)
		}
		options = append(options, option)
	}
	return options
}

// detectVersions asks every agent for its version, all at once.
func (l *launcher) detectVersions() map[string]string {
	ids := harness.IDs()
	found := make([]string, len(ids))
	var wg sync.WaitGroup
	for i, id := range ids {
		wg.Go(func() {
			h, _ := harness.Get(id)
			found[i] = harness.DetectVersion(h)
		})
	}
	wg.Wait()
	versions := make(map[string]string, len(ids))
	for i, id := range ids {
		versions[id] = found[i]
		if found[i] == harness.NotInstalled {
			l.versions.Delete(id) // it may be installed later
		} else {
			l.versions.Store(id, found[i])
		}
	}
	return versions
}

// awaitUpdate waits for the background update check. It returns the newer
// version, or "" when there is none to offer.
func (l *launcher) awaitUpdate() string {
	l.update.Store(l.updateResult())
	return l.availableUpdate()
}

// availableUpdate returns the newer version, or "" when none is known yet.
func (l *launcher) availableUpdate() string {
	result := l.update.Load()
	if result == nil || !result.UpdateAvailable {
		return ""
	}
	return result.LatestVersion
}

// recordUpdate caches the outcome of the update check, once it has arrived.
func (l *launcher) recordUpdate() {
	result, state := l.update.Load(), l.app.state
	if result != nil && (state.LastKnownVersion != result.LatestVersion || state.LastVersionCheck != result.CheckedAt) {
		l.app.saveVersionCheck(result.LatestVersion, result.CheckedAt)
	}
}

// knownSSO reports whether baseURL has said that it offers Enterprise SSO.
func (l *launcher) knownSSO(baseURL string) bool {
	available, _ := l.ssoAvailability.Load(strings.TrimSpace(baseURL))
	known, _ := available.(bool)
	return known
}
