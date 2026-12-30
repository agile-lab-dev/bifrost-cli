package harness

// ClaudeManagedFile is where Claude Code reads its managed file name on goos.
func ClaudeManagedFile(goos, name string) string {
	switch goos {
	case "darwin":
		return "/Library/Application Support/ClaudeCode/" + name
	case "windows":
		return `C:\Program Files\ClaudeCode\` + name
	default:
		return "/etc/claude-code/" + name
	}
}
