package mcp

import (
	"os"
	"runtime"
	"strings"
)

// ManualCommand is the command for the user to run when Bifrost could not: a
// claude command on the configuration in configDir, the value of
// CLAUDE_CONFIG_DIR, quoted for a POSIX shell or for PowerShell on Windows.
func ManualCommand(configDir string, args ...string) string {
	return manualCommand(runtime.GOOS, configDir, os.Getenv("CLAUDE_CONFIG_DIR"), args)
}

func manualCommand(goos, configDir, current string, args []string) string {
	quote := func(value string) string { return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'" }
	if goos == "windows" {
		quote = func(value string) string { return "'" + strings.ReplaceAll(value, "'", "''") + "'" }
	}
	words := make([]string, 0, len(args)+1)
	words = append(words, "claude")
	for _, arg := range args {
		if strings.ContainsAny(arg, " \"'{}$&;|<>()") {
			arg = quote(arg)
		}
		words = append(words, arg)
	}
	command := strings.Join(words, " ")
	switch {
	case configDir != "" && goos == "windows":
		return "$env:CLAUDE_CONFIG_DIR=" + quote(configDir) + "; " + command
	case configDir != "":
		return "CLAUDE_CONFIG_DIR=" + quote(configDir) + " " + command
	// The default directory, from a shell that names another.
	case current != "" && goos == "windows":
		return "$env:CLAUDE_CONFIG_DIR=$null; " + command
	case current != "":
		return "env -u CLAUDE_CONFIG_DIR " + command
	}
	return command
}
