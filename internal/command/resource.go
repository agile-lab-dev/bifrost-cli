package command

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"sort"
	"strings"

	"github.com/maximhq/bifrost/cli/internal/apis"
	"github.com/maximhq/bifrost/cli/internal/client"
	"github.com/maximhq/bifrost/cli/internal/output"
)

// resourceAction describes one ergonomic command backed by a gateway operation.
type resourceAction struct {
	Method      string
	Path        string
	Arguments   []string
	Auth        client.AuthMode
	AcceptsBody bool
	NeedsBody   bool
	RawBody     bool
	ContentType string
	Destructive bool
}

// resourceDescriptor groups the actions exposed for one CLI resource.
type resourceDescriptor struct {
	Description string
	Actions     map[string]resourceAction
}

// resourceRegistry maps first-class CLI names to canonical Bifrost endpoints.
var resourceRegistry = mergeResources(coreResources, platformResources)

// mergeResources joins the two parts of the registry. A name in both is a
// programming error, so it panics.
func mergeResources(first, second map[string]resourceDescriptor) map[string]resourceDescriptor {
	merged := maps.Clone(first)
	for name, descriptor := range second {
		if _, exists := merged[name]; exists {
			panic(fmt.Sprintf("resource %q is declared twice", name))
		}
		merged[name] = descriptor
	}
	return merged
}

// crudActions constructs the standard list/get/create/update/delete action set.
func crudActions(basePath, identifier string, auth client.AuthMode) map[string]resourceAction {
	itemPath := strings.TrimSuffix(basePath, "/") + "/{" + identifier + "}"
	argument := strings.ReplaceAll(identifier, "_", "-")
	return map[string]resourceAction{
		"list":   {Method: http.MethodGet, Path: basePath, Auth: auth},
		"get":    {Method: http.MethodGet, Path: itemPath, Arguments: []string{argument}, Auth: auth},
		"create": {Method: http.MethodPost, Path: basePath, Auth: auth, AcceptsBody: true, NeedsBody: true},
		"update": {Method: http.MethodPut, Path: itemPath, Arguments: []string{argument}, Auth: auth, AcceptsBody: true, NeedsBody: true},
		"delete": {Method: http.MethodDelete, Path: itemPath, Arguments: []string{argument}, Auth: auth, Destructive: true},
	}
}

// readOnlyListAction constructs a list-only resource action set.
func readOnlyListAction(path string) map[string]resourceAction {
	return readOnlyListActionWithAuth(path, client.AuthManagement)
}

// readOnlyListActionWithAuth constructs a list-only resource with explicit auth.
func readOnlyListActionWithAuth(path string, auth client.AuthMode) map[string]resourceAction {
	return map[string]resourceAction{
		"list": {Method: http.MethodGet, Path: path, Auth: auth},
	}
}

// singletonConfigActions constructs get and update operations for one configuration object.
func singletonConfigActions(path string) map[string]resourceAction {
	return map[string]resourceAction{
		"get":    {Method: http.MethodGet, Path: path, Auth: client.AuthManagement},
		"update": {Method: http.MethodPut, Path: path, Auth: client.AuthManagement, AcceptsBody: true, NeedsBody: true},
	}
}

// withActions adds specialized operations to a standard resource action set.
func withActions(base, additions map[string]resourceAction) map[string]resourceAction {
	for name, action := range additions {
		base[name] = action
	}
	return base
}

// runResource executes a declarative resource action.
func (r *Runner) runResource(ctx context.Context, env *environment, resourceName string, args []string) error {
	descriptor := resourceRegistry[resourceName]
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		return r.printResourceHelp(resourceName, descriptor)
	}
	actionName := args[0]
	if resourceName == "virtual-keys" && actionName == "generate" {
		return r.generateVirtualKey(ctx, env, args[1:])
	}
	if resourceName == "credentials" && actionName == "create" && !containsBodyFlag(args[1:]) {
		return r.createProviderCredential(ctx, env, args[1:])
	}
	if resourceName == "models" && actionName == "claude-pricing" {
		return r.claudePricing(ctx, env, args[1:])
	}
	action, ok := descriptor.Actions[actionName]
	if !ok {
		return fmt.Errorf("unknown %s action %q", resourceName, actionName)
	}
	// Browser SSO intentionally cannot enumerate every gateway key. When it is
	// the only available credential, make the familiar list command show just
	// the virtual keys assigned to the signed-in user.
	credentials := env.Client.CredentialsSnapshot()
	if resourceName == "virtual-keys" && actionName == "list" &&
		strings.TrimSpace(credentials.ManagementKey) == "" &&
		strings.TrimSpace(credentials.SessionToken) == "" &&
		strings.TrimSpace(credentials.AgentToken) != "" {
		action = resourceAction{Method: http.MethodGet, Path: "/api/agent/virtual-keys", Auth: client.AuthAgent}
	}
	provided := args[1:]
	if len(provided) < len(action.Arguments) {
		return fmt.Errorf("usage: bifrost %s %s %s", resourceName, actionName, formatArguments(action.Arguments))
	}
	path := action.Path
	for index, argument := range action.Arguments {
		placeholder := "{" + strings.ReplaceAll(argument, "-", "_") + "}"
		path = strings.Replace(path, placeholder, url.PathEscape(provided[index]), 1)
	}

	flags, err := r.parseResourceFlags(resourceName, actionName, provided[len(action.Arguments):])
	if err != nil {
		return err
	}
	body, err := r.resourceBody(resourceName, actionName, action, flags)
	if err != nil {
		return err
	}
	query, err := resourceQuery(actionName, flags)
	if err != nil {
		return err
	}
	if action.Destructive && !flags.yes && !flags.dryRun {
		return fmt.Errorf("refusing destructive operation without --yes; inspect it first with --dry-run")
	}
	headers := http.Header{}
	if action.ContentType != "" {
		headers.Set("Content-Type", action.ContentType)
	}
	request := client.Request{Method: action.Method, Path: path, Query: query, Headers: headers, Body: body, Auth: action.Auth}
	if flags.dryRun {
		return r.printRequestPlan(env, request)
	}
	return r.executeAndPrint(ctx, env, request)
}

// resourceFlags are the flags of one resource action.
type resourceFlags struct {
	body, file            string
	query                 repeatedValue
	dryRun, yes           bool
	limit, offset         int
	search, sortBy, order string
}

// parseResourceFlags parses the flags that follow the positional arguments.
func (r *Runner) parseResourceFlags(resourceName, actionName string, args []string) (resourceFlags, error) {
	fs := flag.NewFlagSet("bifrost "+resourceName+" "+actionName, flag.ContinueOnError)
	fs.SetOutput(r.ErrOut)
	var flags resourceFlags
	fs.StringVar(&flags.body, "body", "", "inline JSON request body")
	fs.StringVar(&flags.file, "file", "", "JSON request body file, or - for stdin")
	fs.Var(&flags.query, "query", "query parameter as key=value; repeatable")
	fs.BoolVar(&flags.dryRun, "dry-run", false, "print the request plan without applying it")
	fs.BoolVar(&flags.yes, "yes", false, "confirm a destructive operation")
	if actionName == "list" {
		fs.IntVar(&flags.limit, "limit", -1, "maximum list results")
		fs.IntVar(&flags.offset, "offset", -1, "list result offset")
		fs.StringVar(&flags.search, "search", "", "server-side list search")
		fs.StringVar(&flags.sortBy, "sort-by", "", "server-side sort field")
		fs.StringVar(&flags.order, "order", "", "server-side sort order")
	}
	if err := r.parse(fs, args); err != nil {
		return flags, err
	}
	if len(fs.Args()) > 0 {
		return flags, fmt.Errorf("unexpected arguments: %s", strings.Join(fs.Args(), " "))
	}
	return flags, nil
}

// resourceBody reads the request body and checks it against what the action takes.
func (r *Runner) resourceBody(resourceName, actionName string, action resourceAction, flags resourceFlags) ([]byte, error) {
	body, err := r.readBody(flags.body, flags.file)
	if err != nil {
		return nil, err
	}
	if len(body) > 0 && !action.AcceptsBody {
		return nil, fmt.Errorf("%s %s does not accept a request body", resourceName, actionName)
	}
	if action.NeedsBody && len(body) == 0 {
		return nil, fmt.Errorf("%s %s requires --body or --file", resourceName, actionName)
	}
	if len(body) > 0 && !action.RawBody && !json.Valid(body) {
		return nil, fmt.Errorf("request body must be valid JSON")
	}
	return body, nil
}

// resourceQuery builds the query from --query and, for list, the list flags.
func resourceQuery(actionName string, flags resourceFlags) (url.Values, error) {
	query, err := parseQuery(flags.query)
	if err != nil {
		return nil, err
	}
	if actionName != "list" {
		return query, nil
	}
	if flags.limit >= 0 {
		query.Set("limit", fmt.Sprint(flags.limit))
	}
	if flags.offset >= 0 {
		query.Set("offset", fmt.Sprint(flags.offset))
	}
	if strings.TrimSpace(flags.search) != "" {
		query.Set("search", strings.TrimSpace(flags.search))
	}
	if strings.TrimSpace(flags.sortBy) != "" {
		query.Set("sort_by", strings.TrimSpace(flags.sortBy))
	}
	if strings.TrimSpace(flags.order) != "" {
		query.Set("order", strings.TrimSpace(flags.order))
	}
	return query, nil
}

// containsBodyFlag reports whether a caller requested the complete JSON workflow.
func containsBodyFlag(args []string) bool {
	for _, argument := range args {
		if argument == "--body" || argument == "--file" || strings.HasPrefix(argument, "--body=") || strings.HasPrefix(argument, "--file=") {
			return true
		}
	}
	return false
}

// createProviderCredential provides safe flags for common token-based providers.
func (r *Runner) createProviderCredential(ctx context.Context, env *environment, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: bifrost credentials create <provider> --name NAME --value-stdin [--model MODEL]")
	}
	provider := strings.TrimSpace(args[0])
	fs := flag.NewFlagSet("bifrost credentials create", flag.ContinueOnError)
	fs.SetOutput(r.ErrOut)
	var name string
	var description string
	var models repeatedValue
	var blacklistedModels repeatedValue
	var weight float64
	var disabled bool
	var keyless bool
	var valueStdin bool
	var dryRun bool
	fs.StringVar(&name, "name", "", "credential name")
	fs.StringVar(&description, "description", "", "credential description")
	fs.Var(&models, "model", "allowed model; repeatable, defaults to *")
	fs.Var(&blacklistedModels, "blacklisted-model", "blocked model; repeatable")
	fs.Float64Var(&weight, "weight", 1, "load-balancing weight")
	fs.BoolVar(&disabled, "disabled", false, "create the credential disabled")
	fs.BoolVar(&keyless, "keyless", false, "create an empty credential for a keyless provider")
	fs.BoolVar(&valueStdin, "value-stdin", false, "read the provider secret from stdin")
	fs.BoolVar(&dryRun, "dry-run", false, "print the request plan without creating the credential")
	if err := r.parse(fs, args[1:]); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("unexpected credentials create arguments: %s", strings.Join(fs.Args(), " "))
	}
	if provider == "" || strings.TrimSpace(name) == "" {
		return fmt.Errorf("provider and --name are required")
	}
	value := ""
	var err error
	if !keyless && !dryRun {
		value, err = r.readSecret("Provider credential: ", valueStdin)
		if err != nil {
			return err
		}
	} else if !keyless {
		value = "<provided-at-apply-time>"
	}
	if len(models) == 0 {
		models = repeatedValue{"*"}
	}
	payload := map[string]any{
		"name": strings.TrimSpace(name), "value": value, "models": []string(models),
		"blacklisted_models": []string(blacklistedModels), "weight": weight,
		"enabled": !disabled, "description": description,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	request := client.Request{
		Method: http.MethodPost, Path: "/api/providers/" + url.PathEscape(provider) + "/keys",
		Body: body, Auth: client.AuthManagement, BodySecrets: []string{value},
	}
	if dryRun {
		// The dry-run plan deliberately reports only body presence, never the secret.
		return r.printRequestPlan(env, request)
	}
	return r.executeAndPrint(ctx, env, request)
}

// generateVirtualKey provides a flag-based alternative to the complete JSON create request.
func (r *Runner) generateVirtualKey(ctx context.Context, env *environment, args []string) error {
	fs := flag.NewFlagSet("bifrost virtual-keys generate", flag.ContinueOnError)
	fs.SetOutput(r.ErrOut)
	var name string
	var description string
	var teamID string
	var customerID string
	var expiresAt string
	var providers repeatedValue
	var allowedModels repeatedValue
	var allowAllProviders bool
	var disableContentLogging bool
	var inactive bool
	var dryRun bool
	fs.StringVar(&name, "name", "", "virtual-key name")
	fs.StringVar(&description, "description", "", "virtual-key description")
	fs.StringVar(&teamID, "team-id", "", "owning team ID")
	fs.StringVar(&customerID, "customer-id", "", "owning customer ID")
	fs.StringVar(&expiresAt, "expires-at", "", "RFC3339 expiration time")
	fs.Var(&providers, "provider", "allowed provider; repeatable")
	fs.Var(&allowedModels, "allowed-model", "allowed model for every supplied provider; repeatable")
	fs.BoolVar(&allowAllProviders, "allow-all-providers", false, "allow every configured provider")
	fs.BoolVar(&disableContentLogging, "disable-content-logging", false, "keep this key's request and response content out of logs and observability exports")
	fs.BoolVar(&inactive, "inactive", false, "create the key disabled")
	fs.BoolVar(&dryRun, "dry-run", false, "print the request plan without creating the key")
	if err := r.parse(fs, args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("unexpected virtual key generation arguments: %s", strings.Join(fs.Args(), " "))
	}
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("--name is required")
	}
	if strings.TrimSpace(teamID) != "" && strings.TrimSpace(customerID) != "" {
		return fmt.Errorf("--team-id and --customer-id are mutually exclusive")
	}
	if len(allowedModels) > 0 && len(providers) == 0 {
		return fmt.Errorf("--allowed-model requires --provider; the restriction is only applied per provider")
	}
	payload := map[string]any{
		"name": strings.TrimSpace(name), "description": description,
		"allow_all_providers": allowAllProviders, "is_active": !inactive,
	}
	if disableContentLogging {
		// Only the "off" decision is a flag: the key otherwise inherits the client setting.
		payload["disable_content_logging"] = true
	}
	if strings.TrimSpace(teamID) != "" {
		payload["team_id"] = strings.TrimSpace(teamID)
	}
	if strings.TrimSpace(customerID) != "" {
		payload["customer_id"] = strings.TrimSpace(customerID)
	}
	if strings.TrimSpace(expiresAt) != "" {
		payload["expires_at"] = strings.TrimSpace(expiresAt)
	}
	if len(providers) > 0 {
		providerConfigs := make([]map[string]any, 0, len(providers))
		for _, provider := range providers {
			config := map[string]any{"provider": strings.TrimSpace(provider)}
			if len(allowedModels) > 0 {
				config["allowed_models"] = []string(allowedModels)
			}
			providerConfigs = append(providerConfigs, config)
		}
		payload["provider_configs"] = providerConfigs
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	request := client.Request{Method: http.MethodPost, Path: "/api/governance/virtual-keys", Body: body, Auth: client.AuthManagement}
	if dryRun {
		return r.printRequestPlan(env, request)
	}
	return r.executeAndPrint(ctx, env, request)
}

// printRequestPlan renders a credential-free dry-run description.
func (r *Runner) printRequestPlan(env *environment, request client.Request) error {
	endpoint, err := client.BuildEndpoint(env.Client.BaseURL, request.Path, request.Query)
	if err != nil {
		return err
	}
	plan := map[string]any{
		"dry_run": true, "method": request.Method, "url": apis.StripUserInfo(endpoint),
		"has_body": len(request.Body) > 0, "auth_mode": request.Auth,
	}
	body, err := json.Marshal(plan)
	if err != nil {
		return err
	}
	return output.Print(r.Out, body, env.Output)
}

// printResourceHelp prints stable action syntax for one resource.
func (r *Runner) printResourceHelp(name string, descriptor resourceDescriptor) error {
	if _, err := fmt.Fprintf(r.Out, "%s: %s\n\n", name, descriptor.Description); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(r.Out, "Usage: bifrost %s <action> [identifiers] [flags]\n\nActions:\n", name); err != nil {
		return err
	}
	actions := make([]string, 0, len(descriptor.Actions))
	width := 15
	for actionName := range descriptor.Actions {
		actions = append(actions, actionName)
		if len(actionName) > width {
			width = len(actionName)
		}
	}
	sort.Strings(actions)
	for _, actionName := range actions {
		action, ok := descriptor.Actions[actionName]
		if !ok {
			continue
		}
		suffix := formatArguments(action.Arguments)
		if suffix != "" {
			suffix = " " + suffix
		}
		if _, err := fmt.Fprintf(r.Out, "  %-*s %s%s\n", width, actionName, action.Method, suffix); err != nil {
			return err
		}
	}
	_, err := fmt.Fprint(r.Out, "\nMutation flags: --body JSON | --file PATH | --dry-run | --yes\nList flags: --limit N | --offset N | --search TERM | --sort-by FIELD | --order ORDER | --query key=value\n")
	return err
}

// formatArguments renders required positional identifiers for help text.
func formatArguments(arguments []string) string {
	formatted := make([]string, len(arguments))
	for index, argument := range arguments {
		formatted[index] = "<" + argument + ">"
	}
	return strings.Join(formatted, " ")
}
