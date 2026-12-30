package command

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"sort"
	"strings"

	"github.com/maximhq/bifrost/cli/internal/app"
	"github.com/maximhq/bifrost/cli/internal/client"
	"github.com/maximhq/bifrost/cli/internal/config"
	"github.com/maximhq/bifrost/cli/internal/envvar"
	"github.com/maximhq/bifrost/cli/internal/harness"
	"github.com/maximhq/bifrost/cli/internal/mcp"
	"github.com/maximhq/bifrost/cli/internal/runtime"
)

// inferencePaths maps ergonomic operation names to canonical JSON endpoints.
var inferencePaths = map[string]string{
	"chat":                   "/v1/chat/completions",
	"completions":            "/v1/completions",
	"responses":              "/v1/responses",
	"embeddings":             "/v1/embeddings",
	"rerank":                 "/v1/rerank",
	"ocr":                    "/v1/ocr",
	"speech":                 "/v1/audio/speech",
	"transcription":          "/v1/audio/transcriptions",
	"image-generation":       "/v1/images/generations",
	"image-edit":             "/v1/images/edits",
	"image-variation":        "/v1/images/variations",
	"video-generation":       "/v1/videos",
	"video-edit":             "/v1/videos/edits",
	"count-tokens":           "/v1/responses/input_tokens",
	"compact":                "/v1/responses/compact",
	"mcp-tool":               "/v1/mcp/tool/execute",
	"async-chat":             "/v1/async/chat/completions",
	"async-completions":      "/v1/async/completions",
	"async-responses":        "/v1/async/responses",
	"async-embeddings":       "/v1/async/embeddings",
	"async-rerank":           "/v1/async/rerank",
	"async-ocr":              "/v1/async/ocr",
	"async-speech":           "/v1/async/audio/speech",
	"async-transcription":    "/v1/async/audio/transcriptions",
	"async-image-generation": "/v1/async/images/generations",
	"async-image-edit":       "/v1/async/images/edits",
	"async-image-variation":  "/v1/async/images/variations",
}

// runChat creates a basic OpenAI-compatible chat completion.
func (r *Runner) runChat(ctx context.Context, env *environment, args []string) error {
	if len(args) > 0 && args[0] == "completions" {
		args = args[1:]
	}
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		_, err := fmt.Fprint(r.Out, "Usage: bifrost chat [completions] [MODEL] [--message role:content ...] [--body JSON|--file PATH] [--stream] [--project-id ID|--project-name NAME] [flags]\n")
		return err
	}
	positionalModel := ""
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		positionalModel = args[0]
		args = args[1:]
	}
	var flags chatFlags
	fs := r.chatFlagSet(env, &flags)
	if err := r.parse(fs, args); err != nil {
		return err
	}
	if err := flags.project.ValidateFlags(fs); err != nil {
		return err
	}
	if len(fs.Args()) > 0 {
		return fmt.Errorf("unexpected chat arguments: %s", strings.Join(fs.Args(), " "))
	}
	if positionalModel != "" {
		if visitedFlag(fs, "model") {
			return fmt.Errorf("model may be supplied positionally or with --model, not both")
		}
		flags.model = positionalModel
	}
	body, err := r.readBody(flags.body, flags.file)
	if err != nil {
		return err
	}
	stream := flags.stream
	if len(body) == 0 {
		if body, err = chatBody(fs, flags); err != nil {
			return err
		}
	} else if !json.Valid(body) {
		return fmt.Errorf("request body must be valid JSON")
	} else if !stream {
		var payload map[string]any
		if json.Unmarshal(body, &payload) == nil {
			stream, _ = payload["stream"].(bool)
		}
	}
	request := client.Request{Method: http.MethodPost, Path: inferencePaths["chat"], Headers: flags.project.Apply(nil), Body: body, Auth: client.AuthInference}
	if stream {
		return env.Client.Stream(ctx, request, r.Out)
	}
	return r.executeAndPrint(ctx, env, request)
}

// chatFlags are the flags of `bifrost chat`.
type chatFlags struct {
	project                           config.Project
	model, system, user               string
	body, file                        string
	messages                          repeatedValue
	stream                            bool
	temperature, topP                 float64
	presencePenalty, frequencyPenalty float64
	count, maxTokens                  int
}

// chatFlagSet returns the chat flag set, which parses into flags.
func (r *Runner) chatFlagSet(env *environment, flags *chatFlags) *flag.FlagSet {
	fs := flag.NewFlagSet("bifrost chat", flag.ContinueOnError)
	fs.SetOutput(r.ErrOut)
	flags.project.BindFlags(fs)
	fs.StringVar(&flags.model, "model", defaultModel(env), "model identifier")
	fs.Var(&flags.messages, "message", "message as role:content; repeatable")
	fs.Var(&flags.messages, "m", "message as role:content; repeatable")
	fs.StringVar(&flags.system, "system", "", "optional system message")
	fs.StringVar(&flags.body, "body", "", "complete JSON request body")
	fs.StringVar(&flags.file, "file", "", "complete JSON request body file, or - for stdin")
	fs.BoolVar(&flags.stream, "stream", false, "request an SSE stream")
	fs.Float64Var(&flags.temperature, "temperature", 0, "sampling temperature")
	fs.Float64Var(&flags.temperature, "t", 0, "sampling temperature")
	fs.Float64Var(&flags.topP, "top-p", 0, "nucleus sampling probability")
	fs.IntVar(&flags.count, "n", 0, "number of completions")
	fs.IntVar(&flags.maxTokens, "max-tokens", 0, "maximum output tokens")
	fs.Float64Var(&flags.presencePenalty, "presence-penalty", 0, "presence penalty")
	fs.Float64Var(&flags.frequencyPenalty, "frequency-penalty", 0, "frequency penalty")
	fs.StringVar(&flags.user, "user", "", "end-user identifier")
	return fs
}

// chatBody builds the request body from the flags, when no complete one is supplied.
func chatBody(fs *flag.FlagSet, flags chatFlags) ([]byte, error) {
	if strings.TrimSpace(flags.model) == "" || len(flags.messages) == 0 {
		return nil, fmt.Errorf("a model and at least one --message are required when a complete body is not supplied")
	}
	requestMessages := []map[string]string{}
	if strings.TrimSpace(flags.system) != "" {
		requestMessages = append(requestMessages, map[string]string{"role": "system", "content": flags.system})
	}
	for _, message := range flags.messages {
		role, content := "user", message
		if parsedRole, parsedContent, ok := strings.Cut(message, ":"); ok && strings.TrimSpace(parsedRole) != "" {
			role, content = strings.TrimSpace(parsedRole), parsedContent
		}
		if strings.TrimSpace(content) == "" {
			return nil, fmt.Errorf("chat messages cannot be empty")
		}
		requestMessages = append(requestMessages, map[string]string{"role": role, "content": content})
	}
	payload := map[string]any{"model": flags.model, "messages": requestMessages, "stream": flags.stream}
	setChatOptionalParameters(fs, payload, flags.temperature, flags.topP, flags.count, flags.maxTokens, flags.presencePenalty, flags.frequencyPenalty, flags.user)
	return json.Marshal(payload)
}

// visitedFlag reports whether a specific flag was explicitly supplied.
func visitedFlag(fs *flag.FlagSet, name string) bool {
	visited := false
	fs.Visit(func(item *flag.Flag) {
		if item.Name == name {
			visited = true
		}
	})
	return visited
}

// setChatOptionalParameters copies only explicitly supplied generation controls.
func setChatOptionalParameters(fs *flag.FlagSet, payload map[string]any, temperature, topP float64, count, maxTokens int, presencePenalty, frequencyPenalty float64, user string) {
	if visitedFlag(fs, "temperature") || visitedFlag(fs, "t") {
		payload["temperature"] = temperature
	}
	if visitedFlag(fs, "top-p") {
		payload["top_p"] = topP
	}
	if visitedFlag(fs, "n") {
		payload["n"] = count
	}
	if visitedFlag(fs, "max-tokens") {
		payload["max_tokens"] = maxTokens
	}
	if visitedFlag(fs, "presence-penalty") {
		payload["presence_penalty"] = presencePenalty
	}
	if visitedFlag(fs, "frequency-penalty") {
		payload["frequency_penalty"] = frequencyPenalty
	}
	if visitedFlag(fs, "user") {
		payload["user"] = user
	}
}

// runInfer invokes any canonical JSON inference endpoint with a complete body.
func (r *Runner) runInfer(ctx context.Context, env *environment, args []string) error {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		operations := make([]string, 0, len(inferencePaths))
		for operation := range inferencePaths {
			operations = append(operations, operation)
		}
		sort.Strings(operations)
		_, err := fmt.Fprintf(r.Out, "Usage: bifrost infer <operation> --body JSON|--file PATH [--header 'Name: value'] [--project-id ID|--project-name NAME] [--stream]\n\nOperations:\n  %s\n", strings.Join(operations, "\n  "))
		return err
	}
	operation := args[0]
	path, ok := inferencePaths[operation]
	if !ok {
		return fmt.Errorf("unknown inference operation %q", operation)
	}
	if operation == "chat" {
		return r.runChat(ctx, env, args[1:])
	}
	fs := flag.NewFlagSet("bifrost infer "+operation, flag.ContinueOnError)
	fs.SetOutput(r.ErrOut)
	var project config.Project
	project.BindFlags(fs)
	var bodyValue string
	var bodyFile string
	var headerFlags repeatedValue
	var stream bool
	fs.StringVar(&bodyValue, "body", "", "inline JSON request body")
	fs.StringVar(&bodyFile, "file", "", "request body file, or - for stdin")
	fs.Var(&headerFlags, "header", "request header as Name: value; repeatable")
	fs.BoolVar(&stream, "stream", false, "copy a streaming response incrementally")
	if err := r.parse(fs, args[1:]); err != nil {
		return err
	}
	if err := project.ValidateFlags(fs); err != nil {
		return err
	}
	if len(fs.Args()) > 0 {
		return fmt.Errorf("unexpected infer arguments: %s", strings.Join(fs.Args(), " "))
	}
	body, err := r.readBody(bodyValue, bodyFile)
	if err != nil {
		return err
	}
	if len(body) == 0 {
		return fmt.Errorf("infer %s requires --body or --file", operation)
	}
	headers, err := parseHeaders(headerFlags)
	if err != nil {
		return err
	}
	contentType := strings.ToLower(strings.TrimSpace(headers.Get("Content-Type")))
	if (contentType == "" || strings.Contains(contentType, "json")) && !json.Valid(body) {
		return fmt.Errorf("request body must be valid JSON")
	}
	request := client.Request{Method: http.MethodPost, Path: path, Headers: project.Apply(headers), Body: body, Auth: client.AuthInference}
	if stream {
		return env.Client.Stream(ctx, request, r.Out)
	}
	return r.executeAndPrint(ctx, env, request)
}

// runHarness launches one coding agent directly with argument passthrough.
func (r *Runner) runHarness(ctx context.Context, env *environment, args []string) error {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		_, err := fmt.Fprintf(r.Out, "Usage: bifrost run <%s> [--model MODEL] [--project-id ID|--project-name NAME] [--worktree NAME [--worktree-base BRANCH]] [--skip-verify] [-- agent arguments]\n", strings.Join(harness.IDs(), "|"))
		return err
	}
	agent, ok := harness.Get(args[0])
	if !ok {
		return fmt.Errorf("unknown coding agent %q", args[0])
	}
	fs := flag.NewFlagSet("bifrost run "+agent.ID, flag.ContinueOnError)
	fs.SetOutput(r.ErrOut)
	var project config.Project
	project.BindFlags(fs)
	flags := runFlags{model: defaultModel(env)}
	fs.StringVar(&flags.model, "model", flags.model, "model identifier")
	fs.BoolVar(&flags.skipVerify, "skip-verify", false, "skip binary and gateway preflight")
	fs.StringVar(&flags.worktree, "worktree", "", "start the agent in a new worktree named NAME, or reuse an existing one")
	fs.StringVar(&flags.base, "worktree-base", "", "branch the new worktree branches from")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if r.checkOnly {
		return errParsed
	}
	if err := project.ValidateFlags(fs); err != nil {
		return err
	}
	if err := harness.ValidateProject(agent.ID, project); err != nil {
		return err
	}
	// The one flag that needs no git is checked before the gateway, so a bad
	// combination fails before anything else does.
	if flags.base != "" && flags.worktree == "" {
		return fmt.Errorf("--worktree-base requires --worktree")
	}
	model, skipVerify := flags.model, flags.skipVerify
	var models []byte // the preflight response, reused for prices
	if !skipVerify {
		if _, err := exec.LookPath(agent.Binary); err != nil {
			return fmt.Errorf("%s is not installed or not in PATH", agent.Label)
		}
		var err error
		if models, err = fetchModels(ctx, env, project); err != nil {
			// authErrorHint already says this when there is no credential.
			return fmt.Errorf("gateway preflight failed: %w", withSignInHint(err))
		}
	}
	credentials := env.Client.CredentialsSnapshot()
	agentToken := strings.TrimSpace(credentials.AgentToken)
	if err := runtime.CheckLaunchAuthentication(agent, agentToken, credentials.VirtualKey); err != nil {
		return err
	}
	// The flow runs after the credential checks: a rejected credential creates
	// nothing.
	dir, err := r.worktreeDir(flags)
	if err != nil {
		return err
	}
	return runtime.RunInteractive(ctx, r.Out, r.ErrOut, runtime.LaunchSpec{
		MCP:          r.attachMCP(ctx, env, agent, dir),
		ClaudeModels: claudeModels(env),
		Harness:      agent, BaseURL: env.Client.BaseURL, VirtualKey: env.VirtualKey, AgentToken: agentToken,
		Context: launchContext(env), StatePath: env.StatePath,
		Project: project, Model: strings.TrimSpace(model), Dir: dir, Args: fs.Args(),
		Models: r.modelLookup(ctx, env, project, models),
	})
}

// attachMCP prepares the gateway's MCP server as the launcher does, with its
// messages on stderr: stdout is the agent's.
func (r *Runner) attachMCP(ctx context.Context, env *environment, agent harness.Harness, dir string) bool {
	messages := r.ErrOut
	if env.Quiet {
		messages = io.Discard
	}
	return mcp.AttachBestEffort(ctx, messages, r.ErrOut, agent, env.Client.BaseURL, env.VirtualKey, dir)
}

// worktreeDir resolves the --worktree flags to the directory the agent runs
// in: the worktree path, or "" for the current directory. The gateway check
// has already run, so a rejected credential creates nothing.
func (r *Runner) worktreeDir(flags runFlags) (string, error) {
	if flags.worktree == "" {
		return "", nil
	}
	path, exists, err := r.worktrees.ResolveWorktree(flags.worktree, flags.base)
	if err != nil {
		return "", err
	}
	if err := validateWorktreeFlags(flags.worktree, flags.base, exists); err != nil {
		return "", err
	}
	return path, nil
}

// modelLookup looks up the gateway's models, for a launch or configure.
// fetched is an already fetched /v1/models response, or nil.
func (r *Runner) modelLookup(ctx context.Context, env *environment, project config.Project, fetched []byte) harness.ModelLookup {
	return app.ModelLookup(func() ([]byte, error) {
		if fetched != nil {
			return fetched, nil
		}
		return fetchModels(ctx, env, project)
	}, r.ErrOut)
}

// fetchModels returns the gateway's /v1/models response for project.
func fetchModels(ctx context.Context, env *environment, project config.Project) ([]byte, error) {
	request := client.Request{Path: "/v1/models", Headers: project.Apply(nil), Auth: client.AuthInference}
	response, err := env.Client.Do(ctx, request)
	if err != nil {
		return nil, authErrorHint(env, request, err)
	}
	return response.Body, nil
}

// launchContext returns the ID of the selected context, or "" for an ad hoc
// gateway, whose nested commands must not load stored credentials.
func launchContext(env *environment) string {
	if env.Profile == nil {
		return ""
	}
	return env.ProfileID
}

// claudeModels returns the selected context's per-role Claude models.
func claudeModels(env *environment) map[string]string {
	if env.Profile == nil {
		return nil
	}
	return env.Profile.ClaudeModels
}

// defaultModel resolves environment, profile, and launcher selection model defaults.
func defaultModel(env *environment) string {
	if model := strings.TrimSpace(environmentDefault(envvar.Model, "")); model != "" {
		return model
	}
	if env.Profile != nil {
		if model := strings.TrimSpace(env.Profile.DefaultModel); model != "" {
			return model
		}
		if selection, ok := env.State.Selections[env.Profile.ID]; ok {
			return strings.TrimSpace(selection.Model)
		}
	}
	return ""
}
