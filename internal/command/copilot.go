package command

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/maximhq/bifrost/cli/internal/apis"
	"github.com/maximhq/bifrost/cli/internal/harness"
	"github.com/maximhq/bifrost/cli/internal/runtime"
)

const copilotAgent = "copilot"

// configureCopilot writes the Bifrost entries into Copilot CLI's files. Copilot
// rewrites them too, so the receipt holds the entries, not the files.
func (r *Runner) configureCopilot(ctx context.Context, env *environment, args []string) error {
	agent, _ := harness.Get(copilotAgent)
	options, err := r.parseConfigureFlags(env, copilotAgent, args)
	if err != nil {
		return err
	}
	command, err := r.configureCommand(env, agent)
	if err != nil {
		return err
	}
	endpoint, err := apis.BuildEndpoint(env.Client.BaseURL, agent.BasePath)
	if err != nil {
		return err
	}
	paths, err := nativeConfigPaths(copilotAgent)
	if err != nil {
		return err
	}
	receiptPath := r.agentReceiptPath(env, copilotAgent)
	// Either file may be shared, because COPILOT_PROVIDERS_CONFIG moves only one.
	for _, path := range paths {
		if err := refuseOtherContext(env.State, receiptPath, copilotAgent, agent.Label, path); err != nil {
			return err
		}
	}
	receipt, err := loadConfigReceipt(receiptPath)
	if err != nil {
		return err
	}
	if receipt != nil && !receiptMatchesManifest(receipt, env.ProfileID, copilotAgent, paths) {
		return manifestMismatchError(agent.Label, env.ProfileID, copilotAgent)
	}
	_, settings, err := readCopilotFiles(paths)
	if err != nil {
		return err
	}
	model, err := settings.SelectModel(options.model)
	if err != nil {
		return err
	}
	listed, complete := r.modelLookup(ctx, env, options.project, nil).Find(model)
	// Read again after the request, so that edits made meanwhile are kept.
	file, settings, err := readCopilotFiles(paths)
	if err != nil {
		return err
	}
	if receipt != nil && !options.force {
		if err := verifyCopilotEntry(receipt, file.Entry()); err != nil {
			return err
		}
	}
	entry, err := file.NewEntry(endpoint, runtime.BuildCommandString(command...), listed, complete)
	if err != nil {
		return err
	}
	if err := entry.SetProject(options.project); err != nil {
		return err
	}
	digest, err := entry.Digest()
	if err != nil {
		return err
	}
	first := receipt == nil
	if first {
		if receipt, err = newCopilotReceipt(env.ProfileID, paths, file, settings); err != nil {
			return err
		}
	}
	receipt.Files[0].ConfiguredSHA256 = digest
	write := func() error { return file.Write(entry, false) }
	if err := writeEntry(write, receipt, receiptPath, first); err != nil {
		return err
	}
	if err := settings.Write(settings.UseModel(model), false); err != nil {
		return err
	}
	_, err = fmt.Fprintf(r.Out, "Configured %s for context %q. Restore it with 'bifrost unconfigure %s'.\n", agent.Label, env.ProfileID, copilotAgent)
	return err
}

func readCopilotFiles(paths []string) (*harness.CopilotProviders, *harness.CopilotSettings, error) {
	file, err := harness.ReadCopilotProviders(paths[0])
	if err != nil {
		return nil, nil, err
	}
	settings, err := harness.ReadCopilotSettings(paths[1])
	if err != nil {
		return nil, nil, err
	}
	return file, settings, nil
}

// newCopilotReceipt records the original Bifrost entry and model value.
func newCopilotReceipt(contextID string, paths []string, file *harness.CopilotProviders, settings *harness.CopilotSettings) (*configReceipt, error) {
	original, err := json.Marshal(file.Entry())
	if err != nil {
		return nil, err
	}
	receipt := newConfigReceipt(contextID, copilotAgent)
	receipt.Files = []configSnapshot{
		{Path: paths[0], Existed: file.Existed(), Original: original},
		{Path: paths[1], Existed: settings.Existed(), Original: settings.Model()},
	}
	return receipt, nil
}

// verifyCopilotEntry refuses to overwrite a Bifrost entry changed since configure.
func verifyCopilotEntry(receipt *configReceipt, current harness.CopilotEntry) error {
	digest, err := current.Digest()
	if err != nil {
		return err
	}
	return verifyEntryDigest(receipt, digest)
}

// restoreCopilot puts back the original entry and model and leaves everything
// else alone. A model the user moved off the gateway is kept.
func restoreCopilot(receipt *configReceipt, force bool) error {
	providers, saved := receipt.Files[0], receipt.Files[1]
	file, settings, err := readCopilotFiles([]string{providers.Path, saved.Path})
	if err != nil {
		return err
	}
	if !force {
		if err := verifyCopilotEntry(receipt, file.Entry()); err != nil {
			return err
		}
	}
	var original harness.CopilotEntry
	if err := json.Unmarshal(providers.Original, &original); err != nil {
		return fmt.Errorf("parse the original Copilot entry: %w", err)
	}
	if err := file.Write(original, !providers.Existed); err != nil {
		return err
	}
	if !settings.UsesBifrost() {
		return nil
	}
	return settings.Write(saved.Original, !saved.Existed)
}
