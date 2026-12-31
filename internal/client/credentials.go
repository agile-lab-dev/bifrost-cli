package client

import "strings"

// InferenceCredential names a credential that inference can use.
type InferenceCredential int

const (
	// NoCredential is the answer without any.
	NoCredential InferenceCredential = iota
	// SSOCredential is the Enterprise browser SSO agent token.
	SSOCredential
	// VirtualKeyCredential is the virtual key.
	VirtualKeyCredential
)

// InferenceOrder says which inference credential comes first.
type InferenceOrder int

const (
	// SSOFirst is the order within one source.
	SSOFirst InferenceOrder = iota
	// VirtualKeyFirst is the order of an exported key and a stored session.
	VirtualKeyFirst
)

// Inference returns the credential that inference uses, and its value.
func (c Credentials) Inference() (InferenceCredential, string) {
	token, key := strings.TrimSpace(c.AgentToken), strings.TrimSpace(c.VirtualKey)
	switch {
	case key != "" && (token == "" || c.Order == VirtualKeyFirst):
		return VirtualKeyCredential, key
	case token != "":
		return SSOCredential, token
	}
	return NoCredential, ""
}

// Launch returns what an agent gets: without the session when the virtual key
// comes first.
func (c Credentials) Launch() (virtualKey, agentToken string) {
	if kind, _ := c.Inference(); kind == VirtualKeyCredential {
		return c.VirtualKey, ""
	}
	return c.VirtualKey, strings.TrimSpace(c.AgentToken)
}

// PreferSSO puts the SSO session first, for what only it can answer.
func (c *Client) PreferSSO() {
	c.credentialsMu.Lock()
	c.credentials.Order = SSOFirst
	c.credentialsMu.Unlock()
}
