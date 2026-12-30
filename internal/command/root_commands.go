package command

import (
	"context"
	"fmt"
	"strings"

	"github.com/maximhq/bifrost/cli/internal/harness"
)

type commandHandler func(*Runner, context.Context, *environment, []string) error

type commandSpec struct {
	offlineHelp bool
	credentials func([]string) credentialRequirements
	handler     commandHandler
}

func fixedCredentials(requirements credentialRequirements) func([]string) credentialRequirements {
	return func([]string) credentialRequirements { return requirements }
}

var commandSpecs = map[string]commandSpec{
	"auth": {
		offlineHelp: true, credentials: authCredentialRequirements,
		handler: func(r *Runner, ctx context.Context, env *environment, args []string) error {
			return r.runAuth(ctx, env, args)
		},
	},
	"usage": {
		offlineHelp: true, credentials: fixedCredentials(credentialAgentToken | credentialAgentVirtualKeyID),
		handler: func(r *Runner, ctx context.Context, env *environment, args []string) error {
			return r.runUsage(ctx, env, args)
		},
	},
	"config": {
		offlineHelp: true, credentials: fixedCredentials(0),
		handler: func(r *Runner, ctx context.Context, env *environment, args []string) error {
			return r.runLocalConfig(ctx, env, args)
		},
	},
	"status": {
		offlineHelp: true, credentials: fixedCredentials(credentialsManagement),
		handler: func(r *Runner, ctx context.Context, env *environment, args []string) error {
			if len(args) > 0 && (args[0] == "--help" || args[0] == "-h") {
				_, err := fmt.Fprintln(r.Out, "Usage: bifrost status")
				return err
			}
			if len(args) != 0 {
				return fmt.Errorf("unexpected status arguments: %s", strings.Join(args, " "))
			}
			return r.runStatus(ctx, env)
		},
	},
	"doctor": {
		offlineHelp: true, credentials: fixedCredentials(credentialsAll),
		handler: func(r *Runner, ctx context.Context, env *environment, args []string) error {
			if len(args) > 0 && (args[0] == "--help" || args[0] == "-h") {
				_, err := fmt.Fprintln(r.Out, "Usage: bifrost doctor")
				return err
			}
			if len(args) != 0 {
				return fmt.Errorf("unexpected doctor arguments: %s", strings.Join(args, " "))
			}
			return r.runDoctor(ctx, env)
		},
	},
	"request": {
		offlineHelp: true, credentials: requestCredentialRequirements,
		handler: func(r *Runner, ctx context.Context, env *environment, args []string) error {
			return r.runRequest(ctx, env, args)
		},
	},
	"http": {
		offlineHelp: true, credentials: httpCredentialRequirements,
		handler: (*Runner).runHTTPCommand,
	},
	"api": {
		credentials: apiCredentialRequirements,
		handler: func(r *Runner, ctx context.Context, env *environment, args []string) error {
			return r.runAPI(ctx, env, args)
		},
	},
	"chat": {
		offlineHelp: true, credentials: fixedCredentials(credentialsInference),
		handler: func(r *Runner, ctx context.Context, env *environment, args []string) error {
			return r.runChat(ctx, env, args)
		},
	},
	"infer": {
		offlineHelp: true, credentials: fixedCredentials(credentialsInference),
		handler: func(r *Runner, ctx context.Context, env *environment, args []string) error {
			return r.runInfer(ctx, env, args)
		},
	},
	"run": {
		offlineHelp: true, credentials: fixedCredentials(credentialsInference),
		handler: func(r *Runner, ctx context.Context, env *environment, args []string) error {
			return r.runHarness(ctx, env, args)
		},
	},
	"configure": {
		offlineHelp: true, credentials: configureCredentialRequirements,
		handler: func(r *Runner, ctx context.Context, env *environment, args []string) error {
			return r.configureHarness(ctx, env, args)
		},
	},
	"unconfigure": {
		offlineHelp: true, credentials: fixedCredentials(0),
		handler: func(r *Runner, ctx context.Context, env *environment, args []string) error {
			return r.unconfigureHarness(ctx, env, args)
		},
	},
	"keys": {
		offlineHelp: true, credentials: func(args []string) credentialRequirements {
			return resourceCredentialRequirements("virtual-keys", args)
		},
		handler: func(r *Runner, ctx context.Context, env *environment, args []string) error {
			return r.runResource(ctx, env, "virtual-keys", args)
		},
	},
}

// configureCredentialRequirements lets vscode, and the agents that store no
// credential, list models with an SSO session; the others persist the virtual
// key itself.
func configureCredentialRequirements(args []string) credentialRequirements {
	if len(args) > 0 {
		agent, _ := harness.Get(args[0])
		if args[0] == vscodeAgent || agent.UsesCredentialCommand() {
			return credentialsInference
		}
	}
	return credentialVirtualKey
}

func (r *Runner) runHTTPCommand(ctx context.Context, env *environment, args []string) error {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		_, err := fmt.Fprintln(r.Out, "Usage: bifrost http request <METHOD> <PATH> [flags]")
		return err
	}
	if args[0] != "request" {
		return fmt.Errorf("unknown http action %q; use 'bifrost http request'", args[0])
	}
	return r.runRequest(ctx, env, args[1:])
}
