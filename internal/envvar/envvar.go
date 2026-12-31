// Package envvar names every BIFROST_ environment variable the CLI reads or sets.
package envvar

// The variables. Their meaning is in All.
const (
	BaseURL           = "BIFROST_BASE_URL"
	Context           = "BIFROST_CONTEXT"
	Output            = "BIFROST_OUTPUT"
	Model             = "BIFROST_MODEL"
	VirtualKey        = "BIFROST_VIRTUAL_KEY"
	ManagementKey     = "BIFROST_MANAGEMENT_KEY"
	SessionToken      = "BIFROST_SESSION_TOKEN"
	AgentToken        = "BIFROST_AGENT_TOKEN"
	AgentRefreshToken = "BIFROST_AGENT_REFRESH_TOKEN" //nolint:gosec // G101: the name of a variable, not a credential
	AgentVirtualKeyID = "BIFROST_AGENT_VIRTUAL_KEY_ID"
	CallbackPort      = "BIFROST_CALLBACK_PORT"
	NoUpdateCheck     = "BIFROST_NO_UPDATE_CHECK"
	Session           = "BIFROST_SESSION"
	StatePath         = "BIFROST_STATE_PATH"
	ClaudeRoleEnv     = "BIFROST_CLAUDE_ROLE_ENV"
	PiAuthCommand     = "BIFROST_PI_AUTH_COMMAND"
	PiAuthDir         = "BIFROST_PI_AUTH_DIR"
)

// Variable describes one of them. An internal one is set by Bifrost itself or
// used for debugging, and the documentation leaves it out.
type Variable struct {
	Name        string
	Description string
	Internal    bool
}

// All lists the variables in the order of the documentation.
var All = []Variable{
	{Name: BaseURL, Description: "Gateway URL"},
	{Name: Context, Description: "Named gateway context"},
	{Name: Output, Description: "Default of `--output`"},
	{Name: Model, Description: "Default model of `chat`, coding agents and `configure`"},
	{Name: VirtualKey, Description: "Inference virtual key"},
	{Name: ManagementKey, Description: "Management API key"},
	{Name: SessionToken, Description: "OSS dashboard session token"},
	{Name: AgentToken, Description: "Enterprise SSO access token, for the current process only"},
	{Name: AgentRefreshToken, Description: "Enterprise SSO refresh token; only `auth status` reads it"},
	{Name: AgentVirtualKeyID, Description: "ID of the assigned virtual key to use with SSO"},
	{Name: CallbackPort, Description: "Fixed loopback port for the Enterprise SSO callback"},
	{Name: NoUpdateCheck, Description: "`1` or `true` skips the launcher's update check"},
	{Name: Session, Description: "Marks a process started by Bifrost", Internal: true},
	{Name: StatePath, Description: "State file handed to nested runs", Internal: true},
	{Name: ClaudeRoleEnv, Description: "Claude role variables that nested launches drop", Internal: true},
	{Name: PiAuthCommand, Description: "Command that prints the credential of a launched Pi", Internal: true},
	{Name: PiAuthDir, Description: "Agent directory that PiAuthCommand applies to", Internal: true},
}
