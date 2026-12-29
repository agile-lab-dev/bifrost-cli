package command

import (
	"strings"

	"github.com/maximhq/bifrost/cli/internal/client"
	"github.com/maximhq/bifrost/cli/internal/operations"
)

type credentialRequirements uint8

const (
	credentialVirtualKey credentialRequirements = 1 << iota
	credentialManagementKey
	credentialSessionToken
	credentialAgentToken
	credentialAgentVirtualKeyID
	credentialsManagement = credentialManagementKey | credentialSessionToken
	credentialsInference  = credentialVirtualKey | credentialAgentToken | credentialAgentVirtualKeyID
	credentialsAll        = credentialsManagement | credentialsInference
)

func authCredentialRequirements(args []string) credentialRequirements {
	if len(args) == 0 {
		return 0
	}
	switch args[0] {
	case "status":
		return credentialsAll
	case "logout":
		return credentialSessionToken | credentialAgentToken
	case "whoami":
		return credentialsManagement | credentialAgentToken
	case "print-token":
		return credentialVirtualKey | credentialAgentToken | credentialAgentVirtualKeyID
	case "select-virtual-key":
		return credentialAgentToken
	default:
		return 0
	}
}

func requestCredentialRequirements(args []string) credentialRequirements {
	if len(args) < 2 {
		return 0
	}
	mode := requestedAuthMode(client.ResolveAuthMode(client.AuthAuto, args[1]), args[2:])
	return credentialsForAuthMode(client.ResolveAuthMode(mode, args[1]))
}

func apiCredentialRequirements(args []string) credentialRequirements {
	if len(args) < 2 || args[0] != "call" {
		return 0
	}
	operation, ok := operations.Find(args[1])
	if !ok {
		return 0
	}
	defaultAuth, _ := parseAuthMode(operation.Auth)
	mode := requestedAuthMode(client.ResolveAuthMode(defaultAuth, operation.Path), args[2:])
	return credentialsForAuthMode(client.ResolveAuthMode(mode, operation.Path))
}

func requestedAuthMode(fallback client.AuthMode, args []string) client.AuthMode {
	mode := fallback
	for index := 0; index < len(args); index++ {
		argument := args[index]
		if strings.HasPrefix(argument, "--auth=") {
			parsed, err := parseAuthMode(strings.TrimPrefix(argument, "--auth="))
			if err == nil {
				mode = parsed
			}
			break
		}
		if argument == "--auth" && index+1 < len(args) {
			parsed, err := parseAuthMode(args[index+1])
			if err == nil {
				mode = parsed
			}
			break
		}
	}
	return mode
}

func httpCredentialRequirements(args []string) credentialRequirements {
	if len(args) == 0 || args[0] != "request" {
		return 0
	}
	return requestCredentialRequirements(args[1:])
}

func resourceCredentialRequirements(name string, args []string) credentialRequirements {
	if len(args) == 0 {
		return 0
	}
	descriptor, ok := resourceRegistry[name]
	if !ok {
		return 0
	}
	action, ok := descriptor.Actions[args[0]]
	if !ok {
		return 0
	}
	if name == "virtual-keys" && args[0] == "list" {
		return credentialsManagement | credentialAgentToken
	}
	return credentialsForAuthMode(client.ResolveAuthMode(action.Auth, action.Path))
}

func credentialsForAuthMode(mode client.AuthMode) credentialRequirements {
	switch mode {
	case client.AuthNone:
		return 0
	case client.AuthManagement:
		return credentialsManagement
	case client.AuthAgent:
		return credentialAgentToken
	case client.AuthInference:
		return credentialsInference
	default:
		return credentialsAll
	}
}
