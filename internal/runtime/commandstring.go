package runtime

import (
	"runtime"
	"strings"
)

// BuildCommandString renders argv for the system shell: an encoded
// PowerShell invocation on Windows, a POSIX-shell-safe command elsewhere.
func BuildCommandString(arguments ...string) string {
	if runtime.GOOS == "windows" {
		return buildPowerShellCommand(arguments...)
	}
	return shellQuote(arguments)
}

// shellQuote quotes every argument for a POSIX shell.
func shellQuote(arguments []string) string {
	quoted := make([]string, 0, len(arguments))
	for _, argument := range arguments {
		if argument == "" {
			quoted = append(quoted, "''")
			continue
		}
		quoted = append(quoted, "'"+strings.ReplaceAll(argument, "'", "'\\''")+"'")
	}
	return strings.Join(quoted, " ")
}
