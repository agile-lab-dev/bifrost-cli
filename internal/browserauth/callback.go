package browserauth

import (
	"bufio"
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const signInCompletePage = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>Bifrost CLI sign-in complete</title>
<style>
:root { color-scheme: light dark; font-family: ui-sans-serif, system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif; }
* { box-sizing: border-box; }
body { margin: 0; min-height: 100vh; display: grid; place-items: center; padding: 24px; background: #f6f7f8; color: #111827; }
main { width: min(576px, 100%); padding: 32px; text-align: center; background: #fff; border: 1px solid #dfe3e8; border-radius: 4px; }
.icon { width: 48px; height: 48px; margin: 0 auto 20px; display: grid; place-items: center; border-radius: 50%; background: #e7f4ef; color: #087f5b; }
.icon svg { width: 24px; height: 24px; }
h1 { margin: 0; font-size: 20px; line-height: 28px; font-weight: 600; letter-spacing: -.025em; }
p { margin: 8px 0 0; color: #6b7280; font-size: 14px; line-height: 20px; }
@media (max-width: 639px) {
  body { padding: 12px; }
  main { padding: 16px; }
}
@media (prefers-color-scheme: dark) {
  body { background: #151719; color: #f9fafb; }
  main { background: #1f2225; border-color: #34383d; box-shadow: none; }
  .icon { background: #123b31; color: #55d6a9; }
  p { color: #a9afb8; }
}
</style>
</head>
<body><main><div class="icon" aria-hidden="true"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M22 11.08V12a10 10 0 1 1-5.93-9.14"/><path d="m9 11 3 3L22 4"/></svg></div><h1>Bifrost CLI sign-in complete</h1><p>You can close this window</p></main></body>
</html>`

// callbackResult carries one validated callback response back to SignIn.
type callbackResult struct {
	response TokenResponse
	err      error
}

// callbackServer validates state, exchanges the one-time authorization code,
// and shows a CLI-specific completion page only after the exchange succeeds.
func callbackServer(expectedState string, results chan<- callbackResult, exchange func(string) (TokenResponse, error)) *http.Server {
	mux := http.NewServeMux()
	mux.HandleFunc(callbackPath, func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Cache-Control", "no-store")
		writer.Header().Set("Content-Type", "text/html; charset=utf-8")
		writer.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
		writer.Header().Set("X-Content-Type-Options", "nosniff")
		if request.Method != http.MethodGet {
			http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		code, err := callbackCode(request.URL.Query(), expectedState)
		if err != nil {
			http.Error(writer, callbackErrorPage(err), http.StatusBadRequest)
			// A wrong-state request is not this sign-in's callback. With a fixed
			// port any local process can send one, so it must not end sign-in.
			if !errors.Is(err, errCallbackStateMismatch) {
				sendCallbackResult(results, callbackResult{err: err})
			}
			return
		}
		response, err := exchange(code)
		if errors.Is(err, errCallbackAlreadyClaimed) {
			http.Error(writer, "Sign-in is already being completed. Return to the terminal.", http.StatusConflict)
			return
		}
		if err != nil {
			http.Error(writer, "Sign-in could not be completed. Return to the terminal and try again.", http.StatusBadGateway)
			sendCallbackResult(results, callbackResult{err: err})
			return
		}
		_, _ = io.WriteString(writer, signInCompletePage)
		sendCallbackResult(results, callbackResult{response: response})
	})
	return &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
}

var (
	errCallbackAlreadyClaimed = errors.New("browser callback was already completed")
	errCallbackStateMismatch  = errors.New("browser callback state did not match")
	errCallbackMissingCode    = errors.New("browser callback did not contain an authorization code")
)

// callbackSignInError is an error the identity provider returned to the callback.
type callbackSignInError struct {
	reason string
}

func (e *callbackSignInError) Error() string {
	return "browser sign-in failed: " + e.reason
}

// callbackCode checks the callback query against this sign-in's state and
// returns its one-time authorization code.
func callbackCode(query url.Values, expectedState string) (string, error) {
	if subtle.ConstantTimeCompare([]byte(query.Get("state")), []byte(expectedState)) != 1 {
		return "", errCallbackStateMismatch
	}
	if providerError := query.Get("error"); providerError != "" {
		return "", &callbackSignInError{reason: providerError}
	}
	code := strings.TrimSpace(query.Get("code"))
	if code == "" {
		return "", errCallbackMissingCode
	}
	return code, nil
}

// callbackErrorPage is the browser-facing text for a rejected callback.
func callbackErrorPage(err error) string {
	var signInErr *callbackSignInError
	switch {
	case errors.Is(err, errCallbackStateMismatch):
		return "Invalid sign-in state. Return to the terminal and try again."
	case errors.As(err, &signInErr):
		return "Sign-in was not completed. Return to the terminal."
	default:
		return "Missing authorization code. Return to the terminal and try again."
	}
}

// listenForCallback binds the loopback callback listener, on CallbackPort when
// one is configured and on an OS-assigned port otherwise. A busy fixed port is
// an error rather than a silent fallback, since only that port is forwarded.
func (c *Client) listenForCallback(ctx context.Context) (net.Listener, error) {
	var listenConfig net.ListenConfig
	if c.CallbackPort == 0 {
		listener, err := listenConfig.Listen(ctx, "tcp4", "127.0.0.1:0")
		if err != nil {
			return nil, fmt.Errorf("listen for browser callback: %w", err)
		}
		return listener, nil
	}
	if c.CallbackPort < 1 || c.CallbackPort > 65535 {
		return nil, fmt.Errorf("callback port %d is out of range 1-65535", c.CallbackPort)
	}
	listener, err := listenConfig.Listen(ctx, "tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(c.CallbackPort)))
	if err != nil {
		return nil, fmt.Errorf("callback port %d is unavailable: %w", c.CallbackPort, err)
	}
	return listener, nil
}

// readPastedCallbacks completes sign-in from a callback URL the user pastes,
// for browsers that cannot reach this machine's loopback listener (SSH
// sessions, containers). Each line is checked against this sign-in's state:
// lines that are not a callback for it are skipped with a warning, while an
// identity-provider error or a failed exchange ends sign-in. The reader may
// stay blocked after sign-in returns; signInDone stops any later line from
// being acted on.
func (c *Client) readPastedCallbacks(signInDone <-chan struct{}, expectedState string, results chan<- callbackResult, exchange func(string) (TokenResponse, error)) {
	scanner := bufio.NewScanner(c.PastedCallback)
	for scanner.Scan() {
		select {
		case <-signInDone:
			return
		default:
		}
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		query, err := pastedCallbackQuery(line)
		if err == nil {
			var code string
			code, err = callbackCode(query, expectedState)
			if err == nil {
				response, exchangeErr := exchange(code)
				if errors.Is(exchangeErr, errCallbackAlreadyClaimed) {
					return
				}
				sendCallbackResult(results, callbackResult{response: response, err: exchangeErr})
				return
			}
			var signInErr *callbackSignInError
			if errors.As(err, &signInErr) {
				sendCallbackResult(results, callbackResult{err: err})
				return
			}
		}
		if c.Warning != nil {
			c.Warning(fmt.Errorf("ignored pasted callback: %w", err))
		}
	}
	// A read error or an over-long line stops the reader; say so rather than
	// leaving the user waiting for the timeout. The listener keeps running.
	if err := scanner.Err(); err != nil && c.Warning != nil {
		select {
		case <-signInDone:
		default:
			c.Warning(fmt.Errorf("stopped reading pasted callbacks: %w", err))
		}
	}
}

// pastedCallbackQuery extracts the callback query from a pasted line: the full
// redirected URL, or just its query string.
func pastedCallbackQuery(line string) (url.Values, error) {
	if parsed, err := url.Parse(line); err == nil && parsed.RawQuery != "" {
		return parsed.Query(), nil
	}
	query, err := url.ParseQuery(strings.TrimPrefix(line, "?"))
	if err != nil || query.Get("state") == "" {
		return nil, errors.New("paste the full address the browser was redirected to, starting with http://127.0.0.1")
	}
	return query, nil
}

// ParseCallbackPort reads a callback port setting. An empty value means no
// fixed port (0); anything else must be a TCP port from 1 to 65535.
func ParseCallbackPort(raw string) (int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, nil
	}
	port, err := strconv.Atoi(raw)
	if err != nil || port < 1 || port > 65535 {
		return 0, fmt.Errorf("invalid callback port %q: must be a number from 1 to 65535", raw)
	}
	return port, nil
}

// sendCallbackResult reports only the first terminal callback outcome.
func sendCallbackResult(results chan<- callbackResult, result callbackResult) {
	select {
	case results <- result:
	default:
	}
}
