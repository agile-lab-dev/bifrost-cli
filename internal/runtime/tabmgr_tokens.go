//go:build !windows

package runtime

import (
	"strconv"
	"strings"
)

type belParserState struct {
	inOSC      bool
	escPending bool
}

func nextInputToken(buf []byte) ([]byte, int, bool, bool) {
	if len(buf) == 0 {
		return nil, 0, false, false
	}

	if buf[0] == prefix || buf[0] == tmuxSafePrefix {
		return buf[:1], 1, true, true
	}

	if buf[0] != 0x1b {
		return buf[:1], 1, false, true
	}

	if len(buf) < 2 {
		return buf[:1], 1, false, true
	}

	if buf[1] == ']' || buf[1] == 'P' || buf[1] == '^' || buf[1] == '_' {
		for i := 2; i < len(buf); i++ {
			if buf[i] == 0x07 {
				return buf[:i+1], i + 1, false, true
			}
			if buf[i] == 0x1b && i+1 < len(buf) && buf[i+1] == '\\' {
				return buf[:i+2], i + 2, false, true
			}
		}
		return nil, 0, false, false
	}

	if buf[1] != '[' && buf[1] != 'O' {
		return buf[:1], 1, false, true
	}

	// X10 mouse tracking reports use CSI M followed by three data bytes.
	if buf[1] == '[' && len(buf) >= 3 && buf[2] == 'M' {
		if len(buf) < 6 {
			return nil, 0, false, false
		}
		return buf[:6], 6, false, true
	}

	for i := 2; i < len(buf); i++ {
		if buf[i] >= 0x40 && buf[i] <= 0x7e {
			token := buf[:i+1]
			return token, i + 1, isPrefixSequence(token), true
		}
	}

	return nil, 0, false, false
}

func isTerminalResponse(seq []byte) bool {
	if len(seq) < 2 || seq[0] != 0x1b {
		return false
	}

	switch seq[1] {
	case ']', 'P', '^', '_':
		return true
	case '[':
		final := seq[len(seq)-1]
		switch final {
		case 'R', 'c', 'n', 't':
			return true
		}
	}

	return false
}

func containsStandaloneBEL(data []byte, state *belParserState) bool {
	if state == nil {
		return false
	}

	found := false
	for _, b := range data {
		if state.inOSC {
			if state.escPending {
				state.escPending = false
				if b == '\\' {
					state.inOSC = false
					continue
				}
				if b == 0x1b {
					state.escPending = true
				}
				continue
			}

			switch b {
			case 0x07:
				state.inOSC = false
			case 0x1b:
				state.escPending = true
			}
			continue
		}

		if state.escPending {
			state.escPending = false
			if b == ']' {
				state.inOSC = true
				continue
			}
			if b == 0x1b {
				state.escPending = true
				continue
			}
		}

		if b == 0x1b {
			state.escPending = true
			continue
		}
		if b == 0x07 {
			found = true
		}
	}

	return found
}

// isPrefixSequence reports whether a CSI sequence encodes a bifrost prefix key
// (Ctrl+B or the tmux-safe Ctrl+G) under the kitty keyboard protocol (CSI u) or
// xterm modifyOtherKeys (CSI 27 ~), so it triggers command mode just like the
// raw single-byte prefix.
func isPrefixSequence(seq []byte) bool {
	if len(seq) < 4 || seq[0] != 0x1b || seq[1] != '[' {
		return false
	}

	final := seq[len(seq)-1]
	body := string(seq[2 : len(seq)-1]) //nolint:gosec // G602: false positive, len(seq) >= 4 was checked

	switch final {
	case 'u':
		parts := strings.Split(body, ";")
		if len(parts) < 2 {
			return false
		}
		if isReleaseEvent(parts[1]) {
			return false
		}
		return isPrefixKeyCode(parts[0]) && modifierHasCtrl(parts[1])
	case '~':
		parts := strings.Split(body, ";")
		if len(parts) < 3 || parts[0] != "27" {
			return false
		}
		if isReleaseEvent(parts[1]) {
			return false
		}
		return isPrefixKeyCode(parts[2]) && modifierHasCtrl(parts[1])
	default:
		return false
	}
}

// isReleaseEvent checks if a kitty keyboard protocol modifier field indicates
// a key release event (event_type 3, encoded as ":3" suffix).
func isReleaseEvent(modField string) bool {
	if idx := strings.IndexByte(modField, ':'); idx >= 0 {
		return modField[idx+1:] == "3"
	}
	return false
}

// isPrefixKeyCode reports whether a CSI codepoint field encodes one of the
// bifrost prefix keys: Ctrl+B (b/B, 98/66) or the tmux-safe Ctrl+G (g/G,
// 103/71). Used so CSI-encoded prefixes (kitty protocol / modifyOtherKeys)
// are recognized the same way as their raw single-byte forms.
func isPrefixKeyCode(s string) bool {
	return s == "98" || s == "66" || s == "103" || s == "71"
}

// parseCtrlDigit checks if a CSI sequence is Ctrl+1..9 and returns the
// 0-based tab index (0..8). Returns -1 if not a Ctrl+digit sequence.
func parseCtrlDigit(seq []byte) int {
	if len(seq) < 4 || seq[0] != 0x1b || seq[1] != '[' {
		return -1
	}
	final := seq[len(seq)-1]
	body := string(seq[2 : len(seq)-1])

	switch final {
	case 'u': // CSI u: \x1b[codepoint;modifiers u
		parts := strings.Split(body, ";")
		if len(parts) < 2 || !modifierHasCtrl(parts[1]) || isReleaseEvent(parts[1]) {
			return -1
		}
		cp, err := strconv.Atoi(parts[0])
		if err != nil {
			return -1
		}
		if cp >= '1' && cp <= '9' {
			return cp - '1'
		}
	case '~': // xterm modkeys: \x1b[27;modifier;codepoint ~
		parts := strings.Split(body, ";")
		if len(parts) < 3 || parts[0] != "27" || !modifierHasCtrl(parts[1]) || isReleaseEvent(parts[1]) {
			return -1
		}
		cp, err := strconv.Atoi(parts[2])
		if err != nil {
			return -1
		}
		if cp >= '1' && cp <= '9' {
			return cp - '1'
		}
	}
	return -1
}

// isCtrlTab checks if a CSI sequence is plain Ctrl+Tab. Ctrl+Shift+Tab is
// distinct input for child CLIs such as Claude Code and must be forwarded.
func isCtrlTab(seq []byte) bool {
	if len(seq) < 4 || seq[0] != 0x1b || seq[1] != '[' {
		return false
	}
	final := seq[len(seq)-1]
	body := string(seq[2 : len(seq)-1])

	switch final {
	case 'u': // CSI u: \x1b[9;5u
		parts := strings.Split(body, ";")
		if len(parts) < 2 || isReleaseEvent(parts[1]) {
			return false
		}
		return parts[0] == "9" && modifierIsCtrlOnly(parts[1])
	case '~': // xterm: \x1b[27;5;9~
		parts := strings.Split(body, ";")
		if len(parts) < 3 || parts[0] != "27" || isReleaseEvent(parts[1]) {
			return false
		}
		return parts[2] == "9" && modifierIsCtrlOnly(parts[1])
	}
	return false
}

func modifierIsCtrlOnly(s string) bool {
	return parseModifierValue(s) == 5
}

func modifierHasCtrl(s string) bool {
	mod := parseModifierValue(s)
	if mod <= 0 {
		return false
	}
	return ((mod - 1) & 4) != 0
}

func parseModifierValue(s string) int {
	if idx := strings.IndexByte(s, ':'); idx >= 0 {
		s = s[:idx]
	}

	mod, err := strconv.Atoi(s)
	if err != nil {
		return 0
	}

	return mod
}
