package command

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/maximhq/bifrost/cli/internal/apis"
	"github.com/maximhq/bifrost/cli/internal/config"
	"github.com/maximhq/bifrost/cli/internal/harness"
	"github.com/maximhq/bifrost/cli/internal/runtime"
)

// configureHarness explicitly writes reversible native configuration for an agent.
func (r *Runner) configureHarness(ctx context.Context, env *environment, args []string) error {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		_, err := fmt.Fprintf(r.Out, `Usage: bifrost configure <%s> [--model MODEL] [--project-id ID|--project-name NAME] [--force]
       bifrost configure vscode [--model MODEL]... [--no-browser] [--force]
`, strings.Join(configurableAgents(), "|"))
		return err
	}
	if args[0] == vscodeAgent {
		return r.configureVSCode(ctx, env, args[1:])
	}
	if args[0] == copilotAgent {
		return r.configureCopilot(ctx, env, args[1:])
	}
	lookup := r.lookupConfigHarness
	if lookup == nil {
		lookup = harness.Get
	}
	agent, ok := lookup(args[0])
	if !ok || !agent.SupportsConfigure() {
		return fmt.Errorf("agent %q does not support persistent Bifrost configuration", args[0])
	}
	options, err := r.parseConfigureFlags(env, agent.ID, args[1:])
	if err != nil {
		return err
	}
	command, err := r.configureCredential(env, agent)
	if err != nil {
		return err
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
	// A receipt of an earlier Pi setup covers auth.json: it is migrated, and a
	// failure rolls back to the files as they were.
	var attemptSnapshot *configReceipt
	if legacyPiReceipt(agent.ID, receipt) {
		reconfiguring = true
		receipt, attemptSnapshot, paths, err = migratePiReceipt(receipt, env.ProfileID, options.force)
	} else {
		receipt, err = prepareConfigReceipt(receipt, receiptPath, env.ProfileID, agent, paths, options.force)
	}
	if err != nil {
		return err
	}
	// Reconfiguring an already-configured agent (receipt.Original still
	// holds the very first pre-Bifrost snapshot) needs its own rollback
	// target: the state immediately before THIS attempt, not the original
	// one. Otherwise a failed reconfigure would revert all the way back to
	// pre-Bifrost and delete the canonical receipt, losing a prior working
	// configuration and its own restore path.
	if reconfiguring && attemptSnapshot == nil {
		attemptSnapshot, err = snapshotConfigFiles(env.ProfileID, agent.ID, paths)
		if err != nil {
			return err
		}
	}
	managed := receipt.ManagedEnv
	if agent.ID == "claude" && reconfiguring && managed == nil {
		if managed, err = harness.ClaudeManagedEnv(paths[0]); err != nil && !options.force {
			return err
		}
	}
	write := nativeWrite{
		env: env, agent: agent, options: options, endpoint: endpoint, command: command,
		receiptPath: receiptPath, paths: paths, receipt: receipt, managed: managed,
		models: r.modelLookup(ctx, env, options.project, nil),
	}
	if err := write.run(); err != nil {
		if reconfiguring {
			return rollbackReconfigureFailure(attemptSnapshot, err)
		}
		return rollbackFailedConfigure(receipt, receiptPath, err)
	}
	if agent.ID == "claude" {
		r.saveClaudeMCP(ctx, env, command, receipt, receiptPath)
	}
	if err := finalizeConfigReceipt(receipt, receiptPath); err != nil {
		return err
	}
	_, err = fmt.Fprintf(r.Out, "Configured %s for context %q. Restore it with 'bifrost unconfigure %s'.\n", agent.Label, env.ProfileID, agent.ID)
	return err
}

// configurableAgents returns the harness IDs that configure accepts.
func configurableAgents() []string {
	return slices.DeleteFunc(harness.IDs(), func(id string) bool {
		agent, _ := harness.Get(id)
		return !agent.SupportsConfigure()
	})
}

// configureOptions are the flags of `bifrost configure`.
type configureOptions struct {
	model   string
	force   bool
	project config.Project
}

// parseConfigureFlags parses and validates the flags that follow the agent name.
func (r *Runner) parseConfigureFlags(env *environment, agentID string, args []string) (configureOptions, error) {
	fs := flag.NewFlagSet("bifrost configure "+agentID, flag.ContinueOnError)
	fs.SetOutput(r.ErrOut)
	var options configureOptions
	options.project.BindFlags(fs)
	fs.StringVar(&options.model, "model", defaultModel(env), "default model")
	fs.BoolVar(&options.force, "force", false, "replace files changed since the last Bifrost configuration")
	if err := r.parse(fs, args); err != nil {
		return options, err
	}
	if fs.NArg() != 0 {
		return options, fmt.Errorf("unexpected configure arguments: %s", strings.Join(fs.Args(), " "))
	}
	if err := options.project.ValidateFlags(fs); err != nil {
		return options, err
	}
	return options, harness.ValidateProject(agentID, options.project)
}

// prepareConfigReceipt checks an existing receipt against this attempt or,
// without one, saves a pending receipt of the current files.
func prepareConfigReceipt(receipt *configReceipt, receiptPath, profileID string, agent harness.Harness, paths []string, force bool) (*configReceipt, error) {
	if receipt == nil {
		receipt, err := snapshotConfigFiles(profileID, agent.ID, paths)
		if err != nil {
			return nil, err
		}
		return receipt, saveConfigReceipt(receiptPath, receipt)
	}
	if err := checkReceipt(receipt, profileID, agent, paths, force); err != nil {
		return nil, err
	}
	return receipt, verifyConfiguredFiles(receipt, force)
}

// checkReceipt refuses a receipt for other files, or one of an attempt that did
// not complete.
func checkReceipt(receipt *configReceipt, profileID string, agent harness.Harness, paths []string, force bool) error {
	if !receiptMatchesManifest(receipt, profileID, agent.ID, paths) {
		return manifestMismatchError(agent.Label, profileID, agent.ID)
	}
	if receipt.Pending && !force {
		return fmt.Errorf("a previous configuration attempt for %s did not complete; rerun with --force to continue, or 'bifrost unconfigure %s --force' to discard it", agent.Label, agent.ID)
	}
	return nil
}

// nativeWrite is what one configure attempt writes into an agent's files.
type nativeWrite struct {
	env         *environment
	agent       harness.Harness
	options     configureOptions
	endpoint    string
	command     []string // credential command, for an agent that runs one
	receiptPath string
	paths       []string
	receipt     *configReceipt
	managed     map[string]string // Claude model variables Bifrost last wrote
	models      harness.ModelLookup
}

// run writes the native config, project headers and Claude role models,
// stopping at the first failure.
func (w nativeWrite) run() error {
	// settings.json is shared by all contexts: undo their role models first.
	if w.agent.ID == "claude" {
		if err := releaseClaudeModels(w.receiptPath, w.paths[0], w.receipt, w.managed); err != nil {
			return err
		}
	}
	if err := w.writeNative(); err != nil {
		return err
	}
	if err := harness.WriteProjectConfig(w.agent.ID, w.paths, w.options.project); err != nil {
		return err
	}
	if w.agent.ID != "claude" {
		return nil
	}
	original, err := originalContent(w.receipt.Files[0])
	if err != nil {
		return err
	}
	w.receipt.ManagedEnv, err = harness.WriteClaudeModels(w.paths[0], w.options.model, claudeModels(w.env), w.managed, original, w.receipt.InheritedEnv)
	return err
}

// writeNative stores the connection with the credential command or the virtual key.
func (w nativeWrite) writeNative() error {
	model := strings.TrimSpace(w.options.model)
	if w.agent.WriteCommandConfig != nil {
		return w.agent.WriteCommandConfig(w.endpoint, w.command, model, w.models)
	}
	if w.agent.WriteHelperConfig != nil {
		return w.agent.WriteHelperConfig(w.endpoint, runtime.BuildCommandString(w.command...), model)
	}
	return w.agent.WriteNativeConfig(w.endpoint, w.env.VirtualKey, model, w.models)
}

// finalizeConfigReceipt records what was written and clears the pending mark.
func finalizeConfigReceipt(receipt *configReceipt, receiptPath string) error {
	if err := recordConfiguredHashes(receipt); err != nil {
		return unfinalizedReceiptError(err)
	}
	receipt.Pending = false
	if err := saveConfigReceipt(receiptPath, receipt); err != nil {
		return unfinalizedReceiptError(err)
	}
	return nil
}

// releaseClaudeModels reverts, in the shared settings file, the role models
// that other contexts' configure receipts own, recording them in receipt.
func releaseClaudeModels(receiptPath, settingsPath string, receipt *configReceipt, managed map[string]string) error {
	others, err := otherReceipts(receiptPath, "claude", settingsPath)
	if err != nil {
		return err
	}
	others = slices.DeleteFunc(others, func(other *configReceipt) bool { return other.Pending })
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
func (r *Runner) unconfigureHarness(ctx context.Context, env *environment, args []string) error {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		_, err := fmt.Fprintf(r.Out, "Usage: bifrost unconfigure <%s> [--force]\n", strings.Join(append(configurableAgents(), vscodeAgent), "|"))
		return err
	}
	agentID := args[0]
	if agent, ok := harness.Get(agentID); ok {
		agentID = agent.ID
	}
	if agent, ok := harness.Get(agentID); agentID != vscodeAgent && (!ok || !agent.SupportsConfigure()) {
		return fmt.Errorf("agent %q does not support persistent Bifrost configuration", agentID)
	}
	fs := flag.NewFlagSet("bifrost unconfigure "+agentID, flag.ContinueOnError)
	fs.SetOutput(r.ErrOut)
	var force bool
	fs.BoolVar(&force, "force", false, "restore even if an agent config changed after configuration")
	if err := r.parse(fs, args[1:]); err != nil {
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
		r.removeClaudeMCP(ctx, receipt, receiptPath)
		if err := os.Remove(receiptPath); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("discard stale configuration receipt: %w", err)
		}
		_, err = fmt.Fprintf(r.Out, "Discarded stale %s configuration receipt without restoring files.\n", agentID)
		return err
	}
	warning, err := restoreAgent(receipt, force)
	if err != nil {
		return err
	}
	r.removeClaudeMCP(ctx, receipt, receiptPath)
	if err := os.Remove(receiptPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove configuration receipt: %w", err)
	}
	_, err = fmt.Fprintf(r.Out, "Restored the pre-Bifrost %s configuration.\n%s", agentID, warning)
	return err
}

// restoreAgent checks for later changes, puts back what receipt captured and
// returns any warning.
func restoreAgent(receipt *configReceipt, force bool) (string, error) {
	if receipt.Agent == vscodeAgent {
		return restoreVSCode(receipt, force) // never pending; compares only its entry
	}
	if receipt.Agent == copilotAgent {
		return "", restoreCopilot(receipt, force) // never pending; compares only its entry
	}
	if receipt.Pending {
		if !force {
			return "", fmt.Errorf("a previous configuration attempt for %q did not complete; rerun with --force to restore the captured originals", receipt.Agent)
		}
	} else if err := verifyConfiguredFiles(receipt, force); err != nil {
		return "", err
	}
	return "", restoreConfigReceipt(receipt)
}

// nativeConfigPaths resolves the exact files changed by persistent agent configuration.
func nativeConfigPaths(agentID string) ([]string, error) {
	return harness.NativeConfigPaths(agentID)
}

// requireVirtualKey rejects configuring without a key to store.
func requireVirtualKey(env *environment) error {
	if strings.TrimSpace(env.VirtualKey) == "" {
		return fmt.Errorf("a virtual key is required; run 'bifrost auth set-virtual-key'")
	}
	return nil
}
