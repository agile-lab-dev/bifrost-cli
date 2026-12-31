package command

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"strings"

	"github.com/maximhq/bifrost/cli/internal/apis"
	"github.com/maximhq/bifrost/cli/internal/browserauth"
	"github.com/maximhq/bifrost/cli/internal/client"
	"github.com/maximhq/bifrost/cli/internal/envvar"
	"github.com/maximhq/bifrost/cli/internal/secrets"
	"github.com/maximhq/bifrost/cli/internal/sessionauth"
)

// authLogin uses Enterprise browser SSO unless the OSS username flow is requested.
func (r *Runner) authLogin(ctx context.Context, env *environment, args []string) error {
	if err := requireNamedAuthContext(env); err != nil {
		return err
	}
	fs := flag.NewFlagSet("bifrost auth login", flag.ContinueOnError)
	fs.SetOutput(r.ErrOut)
	var username string
	var passwordStdin bool
	var noBrowser bool
	var callbackPort string
	fs.StringVar(&username, "username", "", "dashboard admin username")
	fs.BoolVar(&passwordStdin, "password-stdin", false, "read the password from stdin")
	fs.BoolVar(&noBrowser, "no-browser", false, "print the sign-in URL without opening a browser")
	fs.StringVar(&callbackPort, "callback-port", os.Getenv(envvar.CallbackPort), "fixed loopback port for the SSO callback (default: any free port; env "+envvar.CallbackPort+")")
	if err := r.parse(fs, args); err != nil {
		return err
	}
	if strings.TrimSpace(username) == "" {
		port, err := browserauth.ParseCallbackPort(callbackPort)
		if err != nil {
			return err
		}
		return r.authBrowserLogin(ctx, env, noBrowser, port)
	}
	return r.authPasswordLogin(ctx, env, username, passwordStdin)
}

// authBrowserLogin completes Enterprise SSO and stores only opaque Bifrost credentials.
// When stdin is a terminal, the user can also paste the address the browser
// was redirected to, which completes sign-in when the browser cannot reach this
// machine's loopback listener (SSH sessions, containers).
func (r *Runner) authBrowserLogin(ctx context.Context, env *environment, noBrowser bool, callbackPort int) error {
	if env.BrowserAuth == nil {
		return fmt.Errorf("browser authentication is unavailable")
	}
	env.BrowserAuth.CallbackPort = callbackPort
	env.BrowserAuth.PastedCallback = nil
	if r.stdinIsTerminal() {
		env.BrowserAuth.PastedCallback = r.In
	}
	env.BrowserAuth.Authorization = func(target string) {
		if noBrowser {
			fmt.Fprintln(r.ErrOut, "Open this URL to sign in to Bifrost:")
		} else {
			fmt.Fprintln(r.ErrOut, "Opening your browser to sign in to Bifrost...")
			fmt.Fprintln(r.ErrOut, "If the browser does not open, use this URL:")
		}
		fmt.Fprintln(r.ErrOut, apis.StripUserInfo(target))
		if env.BrowserAuth.PastedCallback != nil {
			fmt.Fprintln(r.ErrOut, "If the browser cannot reach this machine (for example over SSH or in a container),")
			fmt.Fprintln(r.ErrOut, "paste the address it was redirected to here and press Enter.")
		}
		fmt.Fprintln(r.ErrOut, "Waiting for authentication...")
	}
	env.BrowserAuth.Warning = func(err error) { fmt.Fprintf(r.ErrOut, "Warning: %v\n", err) }
	authenticator := sessionauth.Authenticator{
		Store: r.Secrets, ProfileID: env.ProfileID, Client: env.BrowserAuth,
	}
	response, err := authenticator.SignIn(ctx, noBrowser)
	if err != nil {
		return err
	}
	env.Client.SetAgentToken(response.AccessToken)
	env.Client.SetAgentVirtualKeyID("")
	if !env.Quiet {
		identity := sessionauth.UserLabel(response.User)
		if _, err := fmt.Fprintf(r.Out, "Signed in to %s as %s using context %q.\n", apis.StripUserInfo(env.Client.BaseURL), identity, env.ProfileID); err != nil {
			return err
		}
		if _, err := fmt.Fprintln(r.Out, "Enterprise SSO now authorizes user-scoped inference. Management commands still require a management API key."); err != nil {
			return err
		}
		if env.AgentAPI != nil {
			if keys, listErr := env.AgentAPI.ListVirtualKeys(ctx); listErr == nil {
				if _, err := fmt.Fprintf(r.Out, "%d assigned virtual key(s) available", len(keys.VirtualKeys)); err != nil {
					return err
				}
				defaultLabel := ""
				for _, key := range keys.VirtualKeys {
					if key.ID == keys.SelectedVirtualKeyID {
						defaultLabel = assignedVirtualKeyLabel(key.Name, key.ID)
						break
					}
				}
				if defaultLabel != "" {
					if _, err := fmt.Fprintf(r.Out, "; default: %s", defaultLabel); err != nil {
						return err
					}
				}
				if _, err := fmt.Fprintln(r.Out, "."); err != nil {
					return err
				}
			} else if _, err := fmt.Fprintf(r.ErrOut, "Warning: signed in, but assigned virtual keys could not be loaded: %v\n", listErr); err != nil {
				return err
			}
		}
	}
	return nil
}

// assignedVirtualKeyLabel returns a readable name and ID without key material.
func assignedVirtualKeyLabel(name, id string) string {
	name = strings.TrimSpace(name)
	id = strings.TrimSpace(id)
	if name == "" {
		return id
	}
	return fmt.Sprintf("%s (%s)", name, id)
}

// authPasswordLogin exchanges an OSS admin password for a dashboard session token.
func (r *Runner) authPasswordLogin(ctx context.Context, env *environment, username string, passwordStdin bool) error {
	password, err := r.readSecret("Password: ", passwordStdin)
	if err != nil {
		return err
	}
	payload, err := json.Marshal(map[string]string{"username": strings.TrimSpace(username), "password": password})
	if err != nil {
		return err
	}
	response, err := env.Client.Do(ctx, client.Request{Method: http.MethodPost, Path: "/api/session/login", Body: payload, Auth: client.AuthNone, BodySecrets: []string{password}})
	if err != nil {
		return err
	}
	token := sessionToken(response)
	if token == "" {
		var parsed struct {
			Token string `json:"token"`
		}
		_ = json.Unmarshal(response.Body, &parsed)
		token = strings.TrimSpace(parsed.Token)
	}
	if token == "" {
		return fmt.Errorf("gateway accepted login but returned no session token cookie")
	}
	if err := r.Secrets.Set(env.ProfileID, secrets.SessionToken, token); err != nil {
		return err
	}
	env.Client.SetSessionToken(token)
	if !env.Quiet {
		if _, err := fmt.Fprintf(r.Out, "Logged in to %s using context %q.\n", apis.StripUserInfo(env.Client.BaseURL), env.ProfileID); err != nil {
			return err
		}
	}
	return nil
}

// sessionToken extracts the dashboard token from a login Set-Cookie header.
func sessionToken(response *client.Response) string {
	httpResponse := &http.Response{Header: response.Header}
	for _, cookie := range httpResponse.Cookies() {
		if cookie.Name == "token" {
			return strings.TrimSpace(cookie.Value)
		}
	}
	return ""
}
