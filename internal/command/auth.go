package command

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"

	"github.com/maximhq/bifrost/cli/internal/client"
	"github.com/maximhq/bifrost/cli/internal/config"
	"github.com/maximhq/bifrost/cli/internal/envvar"
	"github.com/maximhq/bifrost/cli/internal/output"
	"github.com/maximhq/bifrost/cli/internal/resolve"
	"github.com/maximhq/bifrost/cli/internal/secrets"
	"github.com/maximhq/bifrost/cli/internal/sessionauth"
	"golang.org/x/term"
)

// runAuth manages credentials for the selected gateway context.
func (r *Runner) runAuth(ctx context.Context, env *environment, args []string) error {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		_, err := fmt.Fprint(r.Out, `Usage: bifrost auth <status|login|logout|whoami|print-token|select-virtual-key|clear-selection|set-virtual-key|set-management-key|clear-virtual-key|clear-management-key>

"bifrost auth login" uses Enterprise SSO in your browser.
Use --username for the OSS dashboard password flow.
`)
		return err
	}
	switch args[0] {
	case "status":
		return r.authStatus(ctx, env)
	case "login":
		return r.authLogin(ctx, env, args[1:])
	case "logout":
		return r.authLogout(ctx, env)
	case "whoami":
		return r.authWhoAmI(ctx, env)
	case "print-token":
		return r.authPrintToken(ctx, env, args[1:])
	case "select-virtual-key":
		return r.selectAgentVirtualKey(ctx, env, args[1:])
	case "clear-selection":
		return r.clearAgentVirtualKeySelection(env)
	case "set-virtual-key":
		return r.setCredential(env, secrets.VirtualKey, args[1:])
	case "set-management-key":
		return r.setCredential(env, secrets.ManagementKey, args[1:])
	case "clear-virtual-key":
		return r.clearCredential(env, secrets.VirtualKey)
	case "clear-management-key":
		return r.clearCredential(env, secrets.ManagementKey)
	default:
		return fmt.Errorf("unknown auth action %q", args[0])
	}
}

// helperFormats are the --format values of print-token.
var helperFormats = []string{"text", "claude-desktop", "headers", "json"}

// authPrintToken emits a currently valid Enterprise agent credential for
// coding-agent token helpers, optionally with Desktop project headers as JSON.
// With --allow-virtual-key, a context without a session emits its virtual key.
func (r *Runner) authPrintToken(ctx context.Context, env *environment, args []string) error {
	fs := flag.NewFlagSet("bifrost auth print-token", flag.ContinueOnError)
	fs.SetOutput(r.ErrOut)
	browserLogin := fs.Bool("browser-login", false, "sign in using your browser if no agent token is available")
	allowVirtualKey := fs.Bool("allow-virtual-key", false, "print the virtual key if there is no Enterprise SSO session")
	format := fs.String("format", "text", "helper output: text, claude-desktop, headers or json")
	var project config.Project
	project.BindFlags(fs)
	if err := r.parse(fs, args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("usage: bifrost auth print-token [--browser-login] [--allow-virtual-key] [--format text|claude-desktop|headers|json] [--project-id ID|--project-name NAME]")
	}
	if err := project.ValidateFlags(fs); err != nil {
		return err
	}
	if !slices.Contains(helperFormats, *format) {
		return fmt.Errorf("unknown helper format %q", *format)
	}
	if *format != "claude-desktop" && project != (config.Project{}) {
		return fmt.Errorf("project headers require --format claude-desktop")
	}
	signedOut, virtualKey, err := r.printableKey(env, *allowVirtualKey)
	if err != nil {
		return err
	}
	if signedOut && virtualKey == "" {
		if !*browserLogin {
			if *allowVirtualKey {
				return fmt.Errorf("no Enterprise SSO session or virtual key is available; run 'bifrost auth login' or 'bifrost auth set-virtual-key'")
			}
			return fmt.Errorf("no Enterprise SSO session is available; run 'bifrost auth login'")
		}
		loginRunner := *r
		loginRunner.Out = r.ErrOut
		if err := loginRunner.authLogin(ctx, env, nil); err != nil {
			return err
		}
	}
	// The assigned-key selection belongs to the SSO session only.
	token, selection := virtualKey, ""
	if token == "" {
		env.Client.PreferSSO()
		if token, err = r.currentAgentToken(ctx, env, project); err != nil {
			return err
		}
		selection = env.Client.CredentialsSnapshot().AgentVirtualKeyID
	}
	if *format == "claude-desktop" {
		headers := map[string]string{}
		if name, value := project.Header(); name != "" {
			headers[name] = value
		}
		if selection != "" {
			headers[client.AgentVirtualKeyIDHeader] = selection
		}
		return json.NewEncoder(r.Out).Encode(map[string]any{"token": token, "headers": headers})
	}
	if *format == "headers" {
		headers := map[string]string{"Authorization": "Bearer " + token}
		if selection != "" {
			headers[client.AgentVirtualKeyIDHeader] = selection
		}
		return json.NewEncoder(r.Out).Encode(headers)
	}
	if *format == "json" {
		return r.printTokenJSON(env, token, virtualKey != "")
	}
	_, err = fmt.Fprintln(r.Out, token)
	return err
}

// printableKey returns the virtual key that print-token prints in place of the
// session, if any, and whether there is no session.
func (r *Runner) printableKey(env *environment, allowed bool) (signedOut bool, virtualKey string, err error) {
	credentials := env.Client.CredentialsSnapshot()
	signedOut = strings.TrimSpace(credentials.AgentToken) == ""
	if !allowed || (!signedOut && resolve.Order() == client.SSOFirst) {
		return signedOut, "", nil
	}
	key, err := resolve.Secret(r.Secrets, env.Profile, secrets.VirtualKey, envvar.VirtualKey)
	return signedOut, strings.TrimSpace(key), err
}

// currentAgentToken returns a usable agent token, asking the gateway only when
// the recorded expiry does not vouch for the stored one.
func (r *Runner) currentAgentToken(ctx context.Context, env *environment, project config.Project) (string, error) {
	token := strings.TrimSpace(env.Client.CredentialsSnapshot().AgentToken)
	switch sessionauth.CheckToken(r.Secrets, env.ProfileID, token) {
	case sessionauth.TokenFresh:
		return token, nil
	case sessionauth.TokenExpiring:
		// A failed early refresh falls through: the token may still work.
		if refreshed, err := env.Client.RefreshAgent(ctx, token); err == nil {
			return refreshed, nil
		}
	}
	if _, err := env.Client.Do(ctx, client.Request{Path: "/v1/models", Headers: project.Apply(nil), Auth: client.AuthInference}); err != nil {
		return "", fmt.Errorf("validate Enterprise SSO session: %w", withSignInHint(err))
	}
	token = strings.TrimSpace(env.Client.CredentialsSnapshot().AgentToken)
	if token == "" {
		return "", fmt.Errorf("enterprise SSO session returned an empty agent token")
	}
	sessionauth.RecordCheck(r.Secrets, env.ProfileID, token)
	return token, nil
}

// authStatus combines local credential presence with the server auth status.
func (r *Runner) authStatus(ctx context.Context, env *environment) error {
	if err := r.stop(); err != nil {
		return err
	}
	credentials := env.Client.CredentialsSnapshot()
	result := map[string]any{
		"context":                    env.ProfileID,
		"has_virtual_key":            strings.TrimSpace(credentials.VirtualKey) != "",
		"has_management_key":         strings.TrimSpace(credentials.ManagementKey) != "",
		"has_stored_session_token":   strings.TrimSpace(credentials.SessionToken) != "",
		"has_enterprise_sso_session": strings.TrimSpace(credentials.AgentToken) != "",
		"has_agent_refresh_token":    false,
		"agent_virtual_key_id":       credentials.AgentVirtualKeyID,
		"inference_credential_type":  inferenceCredentialType(credentials),
		"management_credential_type": managementCredentialType(credentials),
	}
	if refreshToken, refreshErr := resolve.Secret(r.Secrets, env.Profile, secrets.AgentRefreshToken, envvar.AgentRefreshToken); refreshErr == nil {
		result["has_agent_refresh_token"] = strings.TrimSpace(refreshToken) != ""
	} else {
		result["refresh_token_error"] = refreshErr.Error()
	}
	if env.BrowserAuth != nil {
		if status, statusErr := env.BrowserAuth.CheckStatus(ctx); statusErr == nil {
			result["browser_sso"] = status
		} else {
			result["browser_sso"] = map[string]any{"available": false, "error": statusErr.Error()}
		}
	}
	response, err := env.Client.Do(ctx, client.Request{Path: "/api/session/is-auth-enabled", Auth: client.AuthManagement})
	if err != nil {
		result["server"] = map[string]any{"reachable": false, "error": err.Error()}
	} else {
		var server any
		if json.Unmarshal(response.Body, &server) != nil {
			server = strings.TrimSpace(string(response.Body))
		}
		result["server"] = server
	}
	body, marshalErr := json.Marshal(result)
	if marshalErr != nil {
		return marshalErr
	}
	if env.Quiet {
		return nil
	}
	return output.Print(r.Out, body, env.Output)
}

// inferenceCredentialType reports the effective inference credential precedence.
func inferenceCredentialType(credentials client.Credentials) string {
	switch kind, _ := credentials.Inference(); kind {
	case client.SSOCredential:
		return "enterprise-sso"
	case client.VirtualKeyCredential:
		return "virtual-key"
	case client.NoCredential:
	}
	return "none"
}

// managementCredentialType reports the credential precedence without exposing a secret.
func managementCredentialType(credentials client.Credentials) string {
	if strings.TrimSpace(credentials.ManagementKey) != "" {
		return "management-api-key"
	}
	if strings.TrimSpace(credentials.SessionToken) != "" {
		return "session-token"
	}
	return "none"
}

// authWhoAmI reports either the management identity or the stored Enterprise SSO identity.
func (r *Runner) authWhoAmI(ctx context.Context, env *environment) error {
	if err := r.stop(); err != nil {
		return err
	}
	credentials := env.Client.CredentialsSnapshot()
	if strings.TrimSpace(credentials.ManagementKey) != "" || strings.TrimSpace(credentials.SessionToken) != "" {
		return r.executeAndPrint(ctx, env, client.Request{Path: "/api/governance/users/me/permissions", Auth: client.AuthManagement})
	}
	if strings.TrimSpace(credentials.AgentToken) == "" {
		return fmt.Errorf("not signed in; use 'bifrost auth login' or configure a management API key")
	}
	// The SSO identity is stored per context; an ad hoc run has none.
	if err := requireNamedAuthContext(env); err != nil {
		return err
	}
	// The stored identity belongs to the stored token, not to an exported one.
	if resolve.Override(nil, "", envvar.AgentToken).Value != "" {
		return fmt.Errorf("the SSO identity of %s is unknown; unset it to see the signed-in user", envvar.AgentToken)
	}
	if _, err := env.Client.Do(ctx, client.Request{Path: "/api/agent/virtual-keys", Auth: client.AuthAgent}); err != nil {
		return err
	}
	identity, err := r.Secrets.Get(env.ProfileID, secrets.AgentUser)
	if err != nil {
		return err
	}
	if strings.TrimSpace(identity) == "" {
		return fmt.Errorf("the SSO identity is unavailable; sign in again with 'bifrost auth login'")
	}
	if env.Quiet {
		return nil
	}
	return output.Print(r.Out, []byte(identity), env.Output)
}

// selectAgentVirtualKey validates and stores an assigned-key ID for SSO inference.
func (r *Runner) selectAgentVirtualKey(ctx context.Context, env *environment, args []string) error {
	if err := requireNamedAuthContext(env); err != nil {
		return err
	}
	if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
		return fmt.Errorf("usage: bifrost auth select-virtual-key <id>")
	}
	if err := r.stop(); err != nil {
		return err
	}
	if strings.TrimSpace(env.Client.CredentialsSnapshot().AgentToken) == "" {
		return fmt.Errorf("enterprise SSO is required; run 'bifrost auth login'")
	}
	if env.AgentAPI == nil {
		return fmt.Errorf("agent API client is unavailable")
	}
	requestedID := strings.TrimSpace(args[0])
	keys, err := env.AgentAPI.ListVirtualKeys(ctx)
	if err != nil {
		return err
	}
	if forcedID := strings.TrimSpace(keys.ForcedVirtualKeyID); forcedID != "" && requestedID != forcedID {
		return fmt.Errorf("virtual key %q cannot be selected because your administrator requires %q", requestedID, forcedID)
	}
	selectedLabel := ""
	for _, key := range keys.VirtualKeys {
		if key.ID == requestedID && key.IsActive {
			selectedLabel = assignedVirtualKeyLabel(key.Name, key.ID)
			break
		}
	}
	if selectedLabel == "" {
		return fmt.Errorf("virtual key %q is not active and assigned to the signed-in user", requestedID)
	}
	if err := r.Secrets.Set(env.ProfileID, secrets.AgentVirtualKeyID, requestedID); err != nil {
		return err
	}
	env.Client.SetAgentVirtualKeyID(requestedID)
	if !env.Quiet {
		if _, err := fmt.Fprintf(r.Out, "Selected %s for Enterprise SSO inference in context %q.\n", selectedLabel, env.ProfileID); err != nil {
			return err
		}
	}
	return nil
}

// clearAgentVirtualKeySelection returns SSO inference to the gateway's deterministic default.
func (r *Runner) clearAgentVirtualKeySelection(env *environment) error {
	if err := requireNamedAuthContext(env); err != nil {
		return err
	}
	if err := r.stop(); err != nil {
		return err
	}
	if err := r.Secrets.Delete(env.ProfileID, secrets.AgentVirtualKeyID); err != nil {
		return err
	}
	env.Client.SetAgentVirtualKeyID("")
	if !env.Quiet {
		if _, err := fmt.Fprintf(r.Out, "Cleared the Enterprise SSO virtual-key selection for context %q.\n", env.ProfileID); err != nil {
			return err
		}
	}
	return nil
}

// authLogout invalidates and removes the selected context's user sessions.
func (r *Runner) authLogout(ctx context.Context, env *environment) error {
	if err := requireNamedAuthContext(env); err != nil {
		return err
	}
	if err := r.stop(); err != nil {
		return err
	}
	var requestErr error
	credentials := env.Client.CredentialsSnapshot()
	if strings.TrimSpace(credentials.AgentToken) != "" {
		authenticator := sessionauth.Authenticator{
			Store: r.Secrets, ProfileID: env.ProfileID, Client: env.BrowserAuth,
		}
		requestErr = authenticator.Logout(ctx)
	} else {
		authenticator := sessionauth.Authenticator{Store: r.Secrets, ProfileID: env.ProfileID}
		requestErr = authenticator.Clear()
	}
	if strings.TrimSpace(credentials.SessionToken) != "" {
		_, sessionErr := env.Client.Do(ctx, client.Request{Method: http.MethodPost, Path: "/api/session/logout", Auth: client.AuthManagement})
		if requestErr == nil {
			if sessionErr != nil {
				requestErr = fmt.Errorf("local session removed; gateway logout failed: %w", sessionErr)
			}
		}
	}
	if deleteErr := r.Secrets.Delete(env.ProfileID, secrets.SessionToken); deleteErr != nil {
		return deleteErr
	}
	if requestErr != nil {
		return requestErr
	}
	if !env.Quiet {
		if _, err := fmt.Fprintln(r.Out, "Logged out and removed the stored session credentials."); err != nil {
			return err
		}
	}
	return nil
}

// setCredential reads and stores one secret without writing it to normal config files.
func (r *Runner) setCredential(env *environment, kind secrets.Kind, args []string) error {
	if err := requireNamedAuthContext(env); err != nil {
		return err
	}
	fs := flag.NewFlagSet("bifrost auth set-credential", flag.ContinueOnError)
	fs.SetOutput(r.ErrOut)
	var stdin bool
	fs.BoolVar(&stdin, "stdin", false, "read the credential from stdin")
	if err := r.parse(fs, args); err != nil {
		return err
	}
	value, err := r.readSecret("Credential: ", stdin)
	if err != nil {
		return err
	}
	if err := r.Secrets.Set(env.ProfileID, kind, value); err != nil {
		return err
	}
	if !env.Quiet {
		if _, err := fmt.Fprintf(r.Out, "Stored %s for context %q.\n", kind, env.ProfileID); err != nil {
			return err
		}
	}
	return nil
}

func requireNamedAuthContext(env *environment) error {
	if env == nil || env.Profile == nil {
		return fmt.Errorf("persistent authentication requires a named context; run 'bifrost context add <name> --base-url <url>' first")
	}
	return nil
}

// clearCredential removes one secret from the selected context.
func (r *Runner) clearCredential(env *environment, kind secrets.Kind) error {
	if err := requireNamedAuthContext(env); err != nil {
		return err
	}
	if err := r.stop(); err != nil {
		return err
	}
	if err := r.Secrets.Delete(env.ProfileID, kind); err != nil {
		return err
	}
	if !env.Quiet {
		if _, err := fmt.Fprintf(r.Out, "Removed %s from context %q.\n", kind, env.ProfileID); err != nil {
			return err
		}
	}
	return nil
}

// readSecret reads a line from stdin or hides terminal input when possible.
// The exact bytes the user provided are preserved (only the line terminator
// is stripped), since a gateway may hash and compare a credential without
// trimming it — a value with intentional leading or trailing whitespace must
// not be silently corrupted.
func (r *Runner) readSecret(prompt string, fromStdin bool) (string, error) {
	if fromStdin {
		reader := bufio.NewReader(r.In)
		value, err := reader.ReadString('\n')
		if err != nil && len(value) == 0 {
			return "", fmt.Errorf("read credential from stdin: %w", err)
		}
		value = strings.TrimSuffix(strings.TrimSuffix(value, "\n"), "\r")
		if value == "" {
			return "", fmt.Errorf("credential cannot be empty")
		}
		return value, nil
	}
	file, ok := r.In.(*os.File)
	if !ok || !r.stdinIsTerminal() {
		return "", fmt.Errorf("stdin is not a terminal; use --stdin or --password-stdin")
	}
	if _, err := fmt.Fprint(r.ErrOut, prompt); err != nil {
		return "", err
	}
	value, err := term.ReadPassword(int(file.Fd()))
	if _, printErr := fmt.Fprintln(r.ErrOut); printErr != nil {
		return "", printErr
	}
	if err != nil {
		return "", fmt.Errorf("read credential: %w", err)
	}
	secret := string(value)
	if secret == "" {
		return "", fmt.Errorf("credential cannot be empty")
	}
	return secret, nil
}

// stdinIsTerminal reports whether the runner reads input from an interactive terminal.
func (r *Runner) stdinIsTerminal() bool {
	if r.atTerminal != nil {
		return r.atTerminal()
	}
	file, ok := r.In.(*os.File)
	return ok && term.IsTerminal(int(file.Fd()))
}
