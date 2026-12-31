package command

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/atotto/clipboard"
	"github.com/maximhq/bifrost/cli/internal/apis"
	"github.com/maximhq/bifrost/cli/internal/client"
	"github.com/maximhq/bifrost/cli/internal/config"
	"github.com/maximhq/bifrost/cli/internal/harness"
	"golang.org/x/term"
)

// vscodeAgent is configurable but not a harness: it gets no launcher row.
const vscodeAgent = "vscode"

// vscodeKeyActions are the manual step: only VS Code can write its secret
// storage. The docs list them.
var vscodeKeyActions = [...]string{"run 'Chat: Manage Language Models'", "open the Bifrost provider menu", "choose 'Update API Key'", "paste a virtual key"}

// vscodeKeySteps is vscodeKeyActions as one message.
var vscodeKeySteps = "Set the API key in VS Code: " + strings.Join(vscodeKeyActions[:3], ", ") + " and " + vscodeKeyActions[3] + ".\n"

// ANSI styles of the terminal output.
const (
	styleAlert = "\x1b[1;30;43m" // bold black on yellow
	styleStep  = "\x1b[1;36m"    // bold cyan
	styleDone  = "\x1b[1;32m"    // bold green
	styleReset = "\x1b[0m"
)

// vscodeKeyBanner is vscodeKeySteps, made hard to miss when color is set.
func vscodeKeyBanner(color bool) string {
	if !color {
		return vscodeKeySteps
	}
	var banner strings.Builder
	banner.WriteString("\n" + styleAlert + " ▶ ACTION NEEDED: set the API key in VS Code " + styleReset + "\n\n")
	for i, action := range vscodeKeyActions {
		fmt.Fprintf(&banner, "  %s%d.%s %s\n", styleStep, i+1, styleReset, action)
	}
	banner.WriteString("\n")
	return banner.String()
}

// colorOutput reports whether the output is a terminal that wants color.
func (r *Runner) colorOutput() bool {
	file, ok := r.Out.(*os.File)
	return ok && os.Getenv("NO_COLOR") == "" && term.IsTerminal(int(file.Fd()))
}

// configureVSCode writes the Bifrost provider into VS Code's model list.
func (r *Runner) configureVSCode(ctx context.Context, env *environment, args []string) error {
	options, err := r.parseVSCodeFlags(args)
	if err != nil {
		return err
	}
	paths, err := nativeConfigPaths(vscodeAgent)
	if err != nil {
		return err
	}
	receiptPath := r.agentReceiptPath(env, vscodeAgent)
	if err := refuseOtherContext(env.State, receiptPath, vscodeAgent, "VS Code", paths[0]); err != nil {
		return err
	}
	receipt, err := loadConfigReceipt(receiptPath)
	if err != nil {
		return err
	}
	if receipt != nil && !receiptMatchesManifest(receipt, env.ProfileID, vscodeAgent, paths) {
		return manifestMismatchError(vscodeAgent, env.ProfileID, vscodeAgent)
	}
	models, skipped, err := listVSCodeModels(ctx, env, options.only)
	if err != nil {
		return err
	}
	// Read after the request, so that edits made meanwhile are kept.
	file, err := harness.ReadVSCodeFile(paths[0])
	if err != nil {
		return err
	}
	current := file.Entry()
	if receipt != nil && !options.force {
		if err := verifyVSCodeEntry(receipt, current); err != nil {
			return err
		}
	}
	entry, newSecret, err := harness.NewVSCodeEntry(current, models)
	if err != nil {
		return err
	}
	digest, err := harness.VSCodeEntryDigest(entry)
	if err != nil {
		return err
	}
	first := receipt == nil
	if first {
		receipt = newConfigReceipt(env.ProfileID, vscodeAgent)
		receipt.Files = []configSnapshot{{Path: paths[0], Existed: current != nil, Original: current}}
	}
	receipt.Files[0].ConfiguredSHA256 = digest
	if err := writeEntry(func() error { return file.Write(entry) }, receipt, receiptPath, first); err != nil {
		return err
	}

	return r.reportVSCode(env, options, vscodeResult{
		moved: harness.VSCodeNewOrigins(entry, current), newSecret: newSecret, models: len(models), skipped: skipped,
	})
}

// vscodeOptions are the flags of `bifrost configure vscode`.
type vscodeOptions struct {
	only                          repeatedValue
	force, noBrowser, noClipboard bool
}

// parseVSCodeFlags parses the flags that follow `configure vscode`.
func (r *Runner) parseVSCodeFlags(args []string) (vscodeOptions, error) {
	var options vscodeOptions
	fs := flag.NewFlagSet("bifrost configure "+vscodeAgent, flag.ContinueOnError)
	fs.SetOutput(r.ErrOut)
	fs.Var(&options.only, "model", "model ID to offer; repeatable (default: every chat model)")
	fs.BoolVar(&options.force, "force", false, "replace a Bifrost entry changed since the last configuration")
	fs.BoolVar(&options.noBrowser, "no-browser", false, "do not open a browser or VS Code")
	fs.BoolVar(&options.noClipboard, "no-clipboard", false, "do not copy the virtual key to the clipboard")
	if err := r.parse(fs, args); err != nil {
		return options, err
	}
	if fs.NArg() != 0 {
		return options, fmt.Errorf("unexpected configure arguments: %s", strings.Join(fs.Args(), " "))
	}
	return options, nil
}

// writeEntry runs write, which stores the Bifrost entry, and saves its receipt. The receipt must hold the
// original before the file first changes. A rerun keeps that original and
// records the new entry only once it is written.
func writeEntry(write func() error, receipt *configReceipt, receiptPath string, first bool) error {
	if first {
		if err := saveConfigReceipt(receiptPath, receipt); err != nil {
			return err
		}
	}
	if err := write(); err != nil {
		if first {
			return errors.Join(err, os.Remove(receiptPath))
		}
		return err
	}
	if !first {
		if err := saveConfigReceipt(receiptPath, receipt); err != nil {
			return unfinalizedReceiptError(err)
		}
	}
	return nil
}

// vscodeResult is what one configure attempt changed.
type vscodeResult struct {
	moved     []string // gateway origins the Bifrost entry did not point at before
	newSecret bool
	models    int
	skipped   []string
}

// reportVSCode prints the outcome. When a key is needed, it hands over the
// virtual key, or opens the virtual keys page for a new key reference.
func (r *Runner) reportVSCode(env *environment, options vscodeOptions, result vscodeResult) error {
	var message strings.Builder
	fmt.Fprintf(&message, "Configured VS Code for context %q with %d models. Restore it with 'bifrost unconfigure %s'.\n", env.ProfileID, result.models, vscodeAgent)
	if len(options.only) == 0 && len(result.skipped) > 0 {
		fmt.Fprintf(&message, "Skipped, not chat models with token limits: %s\n", strings.Join(result.skipped, ", "))
	}
	if !result.newSecret && len(result.moved) > 0 {
		fmt.Fprintf(&message, "Warning: the Bifrost provider pointed at %s, and its stored key belongs there.\n", strings.Join(result.moved, ", "))
	}
	var target string // what to open once the steps are printed
	if result.newSecret || len(result.moved) > 0 {
		color := r.colorOutput()
		message.WriteString(vscodeKeyBanner(color))
		if env.VirtualKey == "" {
			keyPage, err := apis.BuildEndpoint(env.Client.BaseURL, "/workspace/governance/virtual-keys")
			if err != nil {
				return err
			}
			fmt.Fprintf(&message, "Copy a virtual key from %s\n", apis.StripUserInfo(keyPage))
			if result.newSecret {
				target = keyPage
			}
			if r.stdinIsTerminal() {
				message.WriteString("To have the key copied for you, store it with 'bifrost auth set-virtual-key' before configuring.\n")
			}
		} else if r.stdinIsTerminal() {
			target = "vscode://"
			copyKey := r.copyToClipboard
			if copyKey == nil {
				copyKey = clipboard.WriteAll
			}
			if !options.noClipboard && copyKey(env.VirtualKey) == nil {
				done := "The virtual key is on your clipboard."
				if color {
					done = styleDone + "✔ " + done + styleReset
				}
				message.WriteString(done + "\n")
			}
		}
	}
	if _, err := io.WriteString(r.Out, message.String()); err != nil {
		return err
	}
	if target != "" && !options.noBrowser {
		_ = env.BrowserAuth.Open(target) // the URL and steps are already printed
	}
	return nil
}

// listVSCodeModels returns the gateway's chat models that VS Code can use and
// the IDs it leaves out. A non-empty only restricts the models to those IDs.
func listVSCodeModels(ctx context.Context, env *environment, only []string) ([]harness.VSCodeModel, []string, error) {
	response, err := env.Client.Do(ctx, client.Request{Path: "/v1/models", Auth: client.AuthInference})
	if err != nil {
		return nil, nil, fmt.Errorf("list models: %w", err)
	}
	listed, err := apis.ParseModelEntries(response.Body)
	if err != nil {
		return nil, nil, err
	}
	url, err := apis.BuildEndpoint(env.Client.BaseURL, "/openai/v1/chat/completions")
	if err != nil {
		return nil, nil, err
	}
	var models []harness.VSCodeModel
	var skipped []string
	for _, model := range listed {
		switch {
		// VS Code requires both limits. Embedding models have no output limit.
		case !model.SupportsChat() || model.MaxInputTokens <= 0 || model.MaxOutputTokens <= 0:
			skipped = append(skipped, printable(model.ID))
		case len(only) == 0 || slices.Contains(only, model.ID):
			models = append(models, harness.VSCodeModel{
				ID: model.ID, Name: model.ID, URL: url, ToolCalling: true, Vision: true,
				MaxInputTokens: model.MaxInputTokens, MaxOutputTokens: model.MaxOutputTokens,
				SupportsReasoningEffort: model.Efforts(),
			})
		}
	}
	for _, id := range only {
		if !slices.ContainsFunc(models, func(model harness.VSCodeModel) bool { return model.ID == id }) {
			return nil, nil, fmt.Errorf("model %q is not a chat model with token limits listed by the gateway", id)
		}
	}
	if len(models) == 0 {
		return nil, nil, errors.New("the gateway lists no chat models with token limits")
	}
	return models, skipped, nil
}

// printable quotes a gateway string that would otherwise control the terminal.
func printable(value string) string {
	if strings.ContainsFunc(value, func(r rune) bool { return !unicode.IsPrint(r) }) {
		return strconv.Quote(value)
	}
	return value
}

// refuseOtherContext protects the files of agentID that all contexts share.
func refuseOtherContext(state *config.State, receiptPath, agentID, label, configPath string) error {
	others, err := otherReceipts(receiptPath, agentID, configPath)
	if err != nil || len(others) == 0 {
		return err
	}
	// An ad hoc --base-url run has no stored context to select or recreate.
	id := others[0].ContextID
	if id == "default" && state.ProfileByID(id) == nil {
		return fmt.Errorf("%s is already configured through --base-url; run 'bifrost --base-url <url> unconfigure %s' first", label, agentID)
	}
	return fmt.Errorf("context %[1]q already configured %[3]s; run 'bifrost --context %[1]s unconfigure %[2]s' first. If that context was deleted, recreate it with 'bifrost context add %[1]s --base-url <url>'", id, agentID, label)
}

// verifyVSCodeEntry refuses to overwrite a Bifrost entry changed since configure.
func verifyVSCodeEntry(receipt *configReceipt, current json.RawMessage) error {
	digest, err := harness.VSCodeEntryDigest(current)
	if err != nil {
		return err
	}
	return verifyEntryDigest(receipt, digest)
}

// verifyEntryDigest compares digest with the one recorded at configure.
func verifyEntryDigest(receipt *configReceipt, digest string) error {
	if digest != receipt.Files[0].ConfiguredSHA256 {
		return fmt.Errorf("the Bifrost entry in %s changed after Bifrost configured it; rerun with --force to overwrite", receipt.Files[0].Path)
	}
	return nil
}

// restoreVSCode puts back the original Bifrost entry and leaves every other
// provider alone, because VS Code rewrites this file itself. It returns a
// warning when the current key would now go to another gateway.
func restoreVSCode(receipt *configReceipt, force bool) (warning string, err error) {
	snapshot := receipt.Files[0]
	file, err := harness.ReadVSCodeFile(snapshot.Path)
	if err != nil {
		return "", err
	}
	current := file.Entry()
	if !force {
		if err := verifyVSCodeEntry(receipt, current); err != nil {
			return "", err
		}
	}
	var entry json.RawMessage
	if snapshot.Existed {
		if entry, err = harness.RestoredVSCodeEntry(snapshot.Original, current); err != nil {
			return "", err
		}
	}
	moved := harness.VSCodeNewOrigins(current, entry)
	if current != nil && len(moved) > 0 && harness.VSCodeAPIKey(current) != harness.VSCodeAPIKey(snapshot.Original) {
		warning = fmt.Sprintf("Warning: the restored Bifrost provider points at %s, but holds the current key.\n%s", strings.Join(moved, ", "), vscodeKeySteps)
	}
	return warning, file.Write(entry)
}
