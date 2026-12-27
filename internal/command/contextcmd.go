package command

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/maximhq/bifrost/cli/internal/apis"
	"github.com/maximhq/bifrost/cli/internal/client"
	"github.com/maximhq/bifrost/cli/internal/config"
	"github.com/maximhq/bifrost/cli/internal/harness"
	"github.com/maximhq/bifrost/cli/internal/output"
	"github.com/maximhq/bifrost/cli/internal/secrets"
)

// runContext manages non-secret gateway profile metadata.
func (r *Runner) runContext(ctx context.Context, args []string, globals globalOptions, format output.Format) error {
	statePath, err := r.resolveStatePath()
	if err != nil {
		return err
	}
	state, err := config.LoadState(statePath)
	if err != nil {
		return err
	}
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		_, err := fmt.Fprint(r.Out, "Usage: bifrost context <list|show|add|use|delete|models|set-model|unset-model>\n")
		return err
	}
	// add and delete have a flag set that prints help; the other actions would
	// take or ignore a --help that follows an argument.
	if len(args) > 1 && (isHelpFlag(args[1]) || args[0] != "add" && args[0] != "delete" && slices.ContainsFunc(args[2:], isHelpFlag)) {
		roles := strings.Join(harness.ClaudeRoles(), "|")
		usage := map[string]string{
			"models":      "Usage: bifrost context models [name-or-id]\n",
			"set-model":   "Usage: bifrost context set-model <" + roles + "> <model>\n",
			"unset-model": "Usage: bifrost context unset-model <" + roles + ">\n",
			"list":        "Usage: bifrost context list\n",
			"show":        "Usage: bifrost context show [name-or-id]\n",
			"current":     "Usage: bifrost context current\n",
			"add":         "Usage: bifrost context add <name> --base-url <url> [--default-model MODEL] [--use]\n",
			"use":         "Usage: bifrost context use <name-or-id>\n",
			"delete":      "Usage: bifrost context delete <name-or-id> --yes\n",
		}
		if text, ok := usage[args[0]]; ok {
			_, err := fmt.Fprint(r.Out, text)
			return err
		}
	}
	switch args[0] {
	case "list":
		return r.listContexts(state, format)
	case "show", "current":
		name := ""
		if len(args) > 1 {
			name = args[1]
		}
		return r.showContext(state, name, format)
	case "models":
		name := ""
		if len(args) > 1 {
			name = args[1]
		}
		return r.showModels(state, name, format)
	case "set-model":
		if len(args) != 3 || strings.TrimSpace(args[2]) == "" {
			return fmt.Errorf("usage: bifrost context set-model <role> <model>")
		}
		return r.setModel(ctx, statePath, state, args[1], strings.TrimSpace(args[2]), globals)
	case "unset-model":
		if len(args) != 2 {
			return fmt.Errorf("usage: bifrost context unset-model <role>")
		}
		return r.setModel(ctx, statePath, state, args[1], "", globals)
	case "add":
		return r.addContext(statePath, state, args[1:])
	case "use":
		return r.useContext(statePath, state, args[1:])
	case "delete":
		return r.deleteContext(statePath, state, args[1:])
	default:
		return fmt.Errorf("unknown context action %q", args[0])
	}
}

// listContexts prints all configured gateway contexts without credentials.
func (r *Runner) listContexts(state *config.State, format output.Format) error {
	rows := make([]map[string]any, 0, len(state.Profiles))
	for _, profile := range state.Profiles {
		rows = append(rows, map[string]any{
			"current": profile.ID == state.LastProfileID,
			"id":      profile.ID, "name": profile.Name, "base_url": profile.BaseURL, "default_model": profile.DefaultModel,
		})
	}
	body, err := json.Marshal(map[string]any{"data": rows})
	if err != nil {
		return err
	}
	return output.Print(r.Out, body, format)
}

// showContext prints one gateway context without credentials.
func (r *Runner) showContext(state *config.State, name string, format output.Format) error {
	if err := r.stop(); err != nil {
		return err
	}
	profile := selectProfile(state, name)
	if profile == nil {
		return errorsForMissingContext(name)
	}
	body, err := json.Marshal(map[string]any{
		"id": profile.ID, "name": profile.Name, "base_url": profile.BaseURL,
		"default_model": profile.DefaultModel, "current": profile.ID == state.LastProfileID,
	})
	if err != nil {
		return err
	}
	return output.Print(r.Out, body, format)
}

// showModels prints one context's Claude role models; unset roles are empty.
func (r *Runner) showModels(state *config.State, name string, format output.Format) error {
	if err := r.stop(); err != nil {
		return err
	}
	profile := selectProfile(state, name)
	if profile == nil {
		return errorsForMissingContext(name)
	}
	row := map[string]any{"context": profile.ID}
	for _, role := range harness.ClaudeRoles() {
		row[role] = profile.ClaudeModels[role]
	}
	body, err := json.Marshal(row)
	if err != nil {
		return err
	}
	return output.Print(r.Out, body, format)
}

// setModel assigns a role model in the current context; an empty model unsets it.
func (r *Runner) setModel(ctx context.Context, statePath string, state *config.State, role, model string, globals globalOptions) error {
	if !slices.Contains(harness.ClaudeRoles(), role) {
		return fmt.Errorf("unknown model role %q; use %s", role, strings.Join(harness.ClaudeRoles(), ", "))
	}
	if err := r.stop(); err != nil {
		return err
	}
	profile := selectProfile(state, "")
	if profile == nil {
		return errorsForMissingContext("")
	}
	message := fmt.Sprintf("Set %s model for context %q.\n", role, profile.Name)
	if model == "" {
		delete(profile.ClaudeModels, role)
		message = fmt.Sprintf("Unset %s model for context %q.\n", role, profile.Name)
	} else {
		if profile.ClaudeModels == nil {
			profile.ClaudeModels = map[string]string{}
		}
		profile.ClaudeModels[role] = model
	}
	if err := config.SaveState(statePath, state); err != nil {
		return err
	}
	if model != "" {
		r.warnUnknownModel(ctx, profile.ID, model, globals)
	}
	_, err := fmt.Fprint(r.Out, message)
	return err
}

// warnUnknownModel warns when the gateway does not list model, or cannot be asked.
func (r *Runner) warnUnknownModel(ctx context.Context, profileID, model string, globals globalOptions) {
	models, err := func() ([]string, error) {
		env, err := r.resolveEnvironment(globalOptions{
			ContextName: profileID, Output: globals.Output, Debug: globals.Debug, Timeout: min(globals.Timeout, 10*time.Second),
		}, credentialsInference)
		if err != nil {
			return nil, err
		}
		response, err := env.Client.Do(ctx, client.Request{Path: "/v1/models", Auth: client.AuthInference})
		if err != nil {
			return nil, err
		}
		return apis.ParseModels(response.Body)
	}()
	if err != nil {
		_, _ = fmt.Fprintf(r.ErrOut, "warning: could not verify model %q with the gateway: %v\n", model, err)
	} else if !slices.Contains(models, model) && !slices.Contains(models, strings.TrimSuffix(model, "[1m]")) {
		_, _ = fmt.Fprintf(r.ErrOut, "warning: the gateway does not list model %q\n", model)
	}
}

// addContext validates and persists a new gateway context.
func (r *Runner) addContext(statePath string, state *config.State, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: bifrost context add <name> --base-url <url>")
	}
	name := strings.TrimSpace(args[0])
	fs := flag.NewFlagSet("bifrost context add", flag.ContinueOnError)
	fs.SetOutput(r.ErrOut)
	var baseURL string
	var model string
	var makeCurrent bool
	fs.StringVar(&baseURL, "base-url", "", "gateway base URL")
	fs.StringVar(&model, "default-model", "", "default model")
	fs.BoolVar(&makeCurrent, "use", false, "make this the current context")
	if err := r.parse(fs, args[1:]); err != nil {
		return err
	}
	if name == "" || strings.TrimSpace(baseURL) == "" {
		return fmt.Errorf("context name and --base-url are required")
	}
	id := contextID(name)
	if id == "" {
		return fmt.Errorf("context name must contain at least one letter or number")
	}
	if state.ResolveProfile(id) != nil || state.ProfileByName(name) != nil {
		return fmt.Errorf("context %q already exists", name)
	}
	profile := config.Profile{ID: id, Name: name, BaseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/"), DefaultModel: strings.TrimSpace(model)}
	state.Profiles = append(state.Profiles, profile)
	if state.LastProfileID == "" || makeCurrent {
		state.LastProfileID = id
	}
	if err := config.SaveState(statePath, state); err != nil {
		return err
	}
	_, err := fmt.Fprintf(r.Out, "Added context %q (%s).\n", name, id)
	return err
}

// useContext selects a configured context for subsequent commands and launches.
func (r *Runner) useContext(statePath string, state *config.State, args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("usage: bifrost context use <name-or-id>")
	}
	if err := r.stop(); err != nil {
		return err
	}
	profile := state.ResolveProfile(args[0])
	if profile == nil {
		return errorsForMissingContext(args[0])
	}
	state.LastProfileID = profile.ID
	if err := config.SaveState(statePath, state); err != nil {
		return err
	}
	_, err := fmt.Fprintf(r.Out, "Using context %q.\n", profile.Name)
	return err
}

// deleteContext removes a context and all of its keyring credentials.
func (r *Runner) deleteContext(statePath string, state *config.State, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: bifrost context delete <name-or-id> --yes")
	}
	profile := state.ResolveProfile(args[0])
	if profile == nil {
		if !r.checkOnly {
			return errorsForMissingContext(args[0])
		}
		profile = &config.Profile{}
	}
	fs := flag.NewFlagSet("bifrost context delete", flag.ContinueOnError)
	fs.SetOutput(r.ErrOut)
	var yes bool
	fs.BoolVar(&yes, "yes", false, "confirm deletion")
	if err := r.parse(fs, args[1:]); err != nil {
		return err
	}
	if !yes {
		return fmt.Errorf("refusing to delete context %q without --yes", profile.Name)
	}
	id := profile.ID
	displayName := profile.Name
	kinds := secrets.Kinds()
	// Snapshot every credential before deleting any of them, so a failure
	// partway through (a delete, or the state save that follows) can be
	// rolled back: secrets.Delete is idempotent, so simply retrying after a
	// failure cannot recover a credential that was already removed.
	snapshot := make(map[secrets.Kind]string, len(kinds))
	for _, kind := range kinds {
		value, err := r.Secrets.Get(id, kind)
		if err != nil {
			return fmt.Errorf("snapshot credentials before deleting context %q: %w", displayName, err)
		}
		snapshot[kind] = value
	}
	restoreOnFailure := func(cause error) error {
		var restoreErrs []error
		for kind, value := range snapshot {
			if value == "" {
				continue
			}
			if err := r.Secrets.Set(id, kind, value); err != nil {
				restoreErrs = append(restoreErrs, err)
			}
		}
		if len(restoreErrs) > 0 {
			return fmt.Errorf("%w (additionally failed to restore credentials: %w)", cause, errors.Join(restoreErrs...))
		}
		return cause
	}
	for _, kind := range kinds {
		if err := r.Secrets.Delete(id, kind); err != nil {
			return restoreOnFailure(err)
		}
	}
	state.DeleteProfile(id)
	if err := config.SaveState(statePath, state); err != nil {
		return restoreOnFailure(err)
	}
	_, err := fmt.Fprintf(r.Out, "Deleted context %q and its stored credentials.\n", displayName)
	return err
}

// contextID converts a display name into a stable local identifier.
func contextID(name string) string {
	var builder strings.Builder
	lastDash := false
	for _, character := range strings.ToLower(strings.TrimSpace(name)) {
		if unicode.IsLetter(character) || unicode.IsDigit(character) {
			builder.WriteRune(character)
			lastDash = false
			continue
		}
		if !lastDash && builder.Len() > 0 {
			builder.WriteByte('-')
			lastDash = true
		}
	}
	return strings.Trim(builder.String(), "-")
}

// errorsForMissingContext returns a consistent missing-context error.
func errorsForMissingContext(name string) error {
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("no gateway context is configured")
	}
	return fmt.Errorf("gateway context %q was not found", name)
}
