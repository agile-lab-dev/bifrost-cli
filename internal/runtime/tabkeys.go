package runtime

// prefix is the primary bifrost prefix key: Ctrl+B (0x02). When pressed, PTY
// output is frozen and bifrost enters tab mode.
const prefix = 0x02

// tmuxSafePrefix is an alternate prefix key: Ctrl+G (0x07). tmux consumes
// Ctrl+B by default, so this gives users a one-press tab selector inside tmux.
const tmuxSafePrefix = 0x07

// The prefix keys, named for the documentation test.
const (
	PrefixKey     = prefix
	TmuxPrefixKey = tmuxSafePrefix
)
