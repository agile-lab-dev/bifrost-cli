package command

import (
	"errors"
	"flag"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/maximhq/bifrost/cli/internal/apis"
	"github.com/maximhq/bifrost/cli/internal/config"
	"github.com/maximhq/bifrost/cli/internal/harness"
)

// configureHarness explicitly writes reversible native configuration for an agent.
func (r *Runner) configureHarness(env *environment, args []string) error {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		_, err := fmt.Fprint(r.Out, "Usage: bifrost configure <claude|codex|gemini|opencode|pi|antigravity> [--model MODEL] [--project-id ID|--project-name NAME] [--force]\n")
		return err
	}
	lookup := r.lookupConfigHarness
	if lookup == nil {
		lookup = harness.Get
	}
	agent, ok := lookup(args[0])
	if !ok || agent.WriteNativeConfig == nil {
		return fmt.Errorf("agent %q does not support persistent Bifrost configuration", args[0])
	}
	fs := flag.NewFlagSet("bifrost configure "+agent.ID, flag.ContinueOnError)
	fs.SetOutput(r.ErrOut)
	var model string
	var force bool
	var project config.Project
	project.BindFlags(fs)
	fs.StringVar(&model, "model", defaultModel(env), "default model")
	fs.BoolVar(&force, "force", false, "replace files changed since the last Bifrost configuration")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("unexpected configure arguments: %s", strings.Join(fs.Args(), " "))
	}
	if err := project.ValidateFlags(fs); err != nil {
		return err
	}
	if err := harness.ValidateProject(agent.ID, project, true); err != nil {
		return err
	}
	if strings.TrimSpace(env.VirtualKey) == "" {
		return fmt.Errorf("a virtual key is required; run 'bifrost auth set-virtual-key'")
	}
	endpoint, err := apis.BuildEndpoint(env.Client.BaseURL, agent.BasePath)
	if err != nil {
		return err
	}
	paths, err := nativeConfigPaths(agent.ID)
	if err != nil {
		return err
	}
	receiptPath := r.agentReceiptPath(env, agent.ID)
	receipt, err := loadConfigReceipt(receiptPath)
	if err != nil {
		return err
	}
	paths = receiptConfigPaths(agent.ID, paths, receipt)
	reconfiguring := receipt != nil && !receipt.Pending
	if receipt != nil {
		if !receiptMatchesManifest(receipt, env.ProfileID, agent.ID, paths) {
			return fmt.Errorf("configuration receipt for %s in context %q does not match the current file manifest; discard it with 'bifrost unconfigure %s --force' before reconfiguring", agent.Label, env.ProfileID, agent.ID)
		}
		if receipt.Pending && !force {
			return fmt.Errorf("a previous configuration attempt for %s did not complete; rerun with --force to continue, or 'bifrost unconfigure %s --force' to discard it", agent.Label, agent.ID)
		}
		if err := verifyConfiguredFiles(receipt, force); err != nil {
			return err
		}
	} else {
		receipt, err = snapshotConfigFiles(env.ProfileID, agent.ID, paths)
		if err != nil {
			return err
		}
		if err := saveConfigReceipt(receiptPath, receipt); err != nil {
			return err
		}
	}
	// Reconfiguring an already-configured agent (receipt.Original still
	// holds the very first pre-Bifrost snapshot) needs its own rollback
	// target: the state immediately before THIS attempt, not the original
	// one. Otherwise a failed reconfigure would revert all the way back to
	// pre-Bifrost and delete the canonical receipt, losing a prior working
	// configuration and its own restore path.
	var attemptSnapshot *configReceipt
	if reconfiguring {
		attemptSnapshot, err = snapshotConfigFiles(env.ProfileID, agent.ID, paths)
		if err != nil {
			return err
		}
	}
	managed := receipt.ManagedEnv
	if agent.ID == "claude" && reconfiguring && managed == nil {
		if managed, err = harness.ClaudeManagedEnv(paths[0]); err != nil && !force {
			return err
		}
	}
	// settings.json is shared by all contexts: undo their role models first.
	var writeErr error
	if agent.ID == "claude" {
		writeErr = releaseClaudeModels(receiptPath, paths[0], receipt, managed)
	}
	if writeErr == nil {
		writeErr = agent.WriteNativeConfig(endpoint, env.VirtualKey, strings.TrimSpace(model))
	}
	if writeErr == nil {
		writeErr = harness.WriteProjectConfig(agent.ID, paths, project)
	}
	if writeErr == nil && agent.ID == "claude" {
		var original []byte
		if original, writeErr = originalContent(receipt.Files[0]); writeErr == nil {
			receipt.ManagedEnv, writeErr = harness.WriteClaudeModels(paths[0], model, claudeModels(env), managed, original, receipt.InheritedEnv)
		}
	}
	if err := writeErr; err != nil {
		if reconfiguring {
			return rollbackReconfigureFailure(attemptSnapshot, err)
		}
		return rollbackFailedConfigure(receipt, receiptPath, err)
	}
	if err := recordConfiguredHashes(receipt); err != nil {
		return fmt.Errorf("configuration was written but its restoration receipt could not be finalized: %w", err)
	}
	receipt.Pending = false
	if err := saveConfigReceipt(receiptPath, receipt); err != nil {
		return fmt.Errorf("configuration was written but its restoration receipt could not be finalized: %w", err)
	}
	_, err = fmt.Fprintf(r.Out, "Configured %s for context %q. Restore it with 'bifrost unconfigure %s'.\n", agent.Label, env.ProfileID, agent.ID)
	return err
}

// releaseClaudeModels reverts, in the shared settings file, the role models
// that other contexts' configure receipts own, recording them in receipt.
func releaseClaudeModels(receiptPath, settingsPath string, receipt *configReceipt, managed map[string]string) error {
	matches, err := os.ReadDir(filepath.Dir(receiptPath))
	if err != nil {
		return err
	}
	var others []*configReceipt
	for _, entry := range matches {
		path := filepath.Join(filepath.Dir(receiptPath), entry.Name())
		if path == receiptPath || !strings.HasSuffix(path, "-claude.json") {
			continue
		}
		other, err := loadConfigReceipt(path)
		if err != nil {
			return err
		}
		if other != nil && !other.Pending && len(other.Files) > 0 && other.Files[0].Path == settingsPath {
			others = append(others, other)
		}
	}
	slices.SortFunc(others, func(a, b *configReceipt) int { return b.CreatedAt.Compare(a.CreatedAt) })
	released := map[string]any{}
	for _, other := range others {
		theirs := other.ManagedEnv
		if theirs == nil {
			if theirs, err = harness.ClaudeManagedEnv(settingsPath); err != nil {
				return err
			}
		}
		original, err := originalContent(other.Files[0])
		if err != nil {
			return err
		}
		if err := harness.ReleaseClaudeModels(settingsPath, theirs, managed, original, other.InheritedEnv, released); err != nil {
			return err
		}
	}
	if len(released) > 0 {
		if receipt.InheritedEnv == nil {
			receipt.InheritedEnv = map[string]any{}
		}
		maps.Copy(receipt.InheritedEnv, released)
	}
	return nil
}

// unconfigureHarness restores the exact files captured before explicit configuration.
func (r *Runner) unconfigureHarness(env *environment, args []string) error {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		_, err := fmt.Fprint(r.Out, "Usage: bifrost unconfigure <claude|codex|gemini|opencode|pi|antigravity> [--force]\n")
		return err
	}
	agentID := args[0]
	if agent, ok := harness.Get(agentID); ok {
		agentID = agent.ID
	}
	if agent, ok := harness.Get(agentID); !ok || agent.WriteNativeConfig == nil {
		return fmt.Errorf("agent %q does not support persistent Bifrost configuration", agentID)
	}
	fs := flag.NewFlagSet("bifrost unconfigure "+agentID, flag.ContinueOnError)
	fs.SetOutput(r.ErrOut)
	var force bool
	fs.BoolVar(&force, "force", false, "restore even if an agent config changed after configuration")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("unexpected unconfigure arguments: %s", strings.Join(fs.Args(), " "))
	}
	receiptPath := r.agentReceiptPath(env, agentID)
	receipt, err := loadConfigReceipt(receiptPath)
	if err != nil {
		return err
	}
	if receipt == nil {
		return fmt.Errorf("no configuration receipt exists for %q in context %q", agentID, env.ProfileID)
	}
	if receipt.ContextID != env.ProfileID || receipt.Agent != agentID {
		return fmt.Errorf("configuration receipt for %q in context %q does not match", agentID, env.ProfileID)
	}
	paths, err := nativeConfigPaths(agentID)
	// The Antigravity profile depends on SHELL and ZDOTDIR, which may differ
	// from configure time; only unconfigure trusts the validated recorded paths
	// (and verifyConfiguredFiles still checks their configured hashes).
	if agentID == "antigravity" && (err != nil || !receiptMatchesManifest(receipt, env.ProfileID, agentID, paths)) {
		if recorded, ok := recordedAntigravityPaths(receipt); ok {
			paths, err = recorded, nil
		}
	}
	if err != nil {
		return err
	}
	paths = receiptConfigPaths(agentID, paths, receipt)
	if !receiptMatchesManifest(receipt, env.ProfileID, agentID, paths) {
		if !force {
			return fmt.Errorf("configuration receipt for %s in context %q has a stale file manifest; rerun with --force to discard it without restoring files", agentID, env.ProfileID)
		}
		if err := os.Remove(receiptPath); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("discard stale configuration receipt: %w", err)
		}
		_, err = fmt.Fprintf(r.Out, "Discarded stale %s configuration receipt without restoring files.\n", agentID)
		return err
	}
	if receipt.Pending {
		if !force {
			return fmt.Errorf("a previous configuration attempt for %q did not complete; rerun with --force to restore the captured originals", agentID)
		}
	} else if err := verifyConfiguredFiles(receipt, force); err != nil {
		return err
	}
	if err := restoreConfigReceipt(receipt); err != nil {
		return err
	}
	if err := os.Remove(receiptPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove configuration receipt: %w", err)
	}
	_, err = fmt.Fprintf(r.Out, "Restored the pre-Bifrost %s configuration.\n", agentID)
	return err
}

// nativeConfigPaths resolves the exact files changed by persistent agent configuration.
func nativeConfigPaths(agentID string) ([]string, error) {
	return harness.NativeConfigPaths(agentID)
}
