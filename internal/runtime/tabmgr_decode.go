//go:build !windows

package runtime

import (
	"strconv"
	"strings"
)

type mouseEvent struct {
	x      int
	y      int
	button int
	press  bool
	motion bool
	wheel  bool
}

func decodeCommandByte(token []byte) (byte, bool) {
	if len(token) == 1 {
		return token[0], true
	}

	if len(token) < 4 || token[0] != 0x1b || token[1] != '[' {
		return 0, false
	}

	final := token[len(token)-1]
	body := string(token[2 : len(token)-1])

	switch final {
	case 'u':
		parts := strings.Split(body, ";")
		if len(parts) < 1 || (len(parts) >= 2 && isReleaseEvent(parts[1])) {
			return 0, false
		}
		cp, err := strconv.Atoi(parts[0])
		if err != nil {
			return 0, false
		}
		return decodeASCIICommandCodepoint(cp)
	case '~':
		parts := strings.Split(body, ";")
		if len(parts) < 3 || parts[0] != "27" || isReleaseEvent(parts[1]) {
			return 0, false
		}
		cp, err := strconv.Atoi(parts[2])
		if err != nil {
			return 0, false
		}
		return decodeASCIICommandCodepoint(cp)
	default:
		return 0, false
	}
}

// decodeCommandNavigationByte maps arrow-key escape sequences to the command
// overlay's existing h/j/k/l navigation bytes.
func decodeCommandNavigationByte(token []byte) (byte, bool) {
	switch string(token) {
	case "\x1b[A":
		return 'k', true
	case "\x1b[B":
		return 'j', true
	case "\x1b[C":
		return 'l', true
	case "\x1b[D":
		return 'h', true
	}
	return 0, false
}

// isCSIu checks if a token is a kitty keyboard protocol CSI u sequence.
func isCSIu(seq []byte) bool {
	return len(seq) >= 4 && seq[0] == 0x1b && seq[1] == '[' && seq[len(seq)-1] == 'u'
}

// decodeCSIu translates a kitty keyboard protocol CSI u sequence into standard
// terminal input bytes suitable for forwarding to a PTY. Returns nil for key
// release events (event_type 3) which should be silently dropped.
func decodeCSIu(seq []byte) []byte {
	body := string(seq[2 : len(seq)-1])
	parts := strings.Split(body, ";")
	if len(parts) < 1 {
		return nil
	}

	cpStr := parts[0]
	// Strip sub-parameters (e.g. shifted-key, base-layout-key)
	if idx := strings.IndexByte(cpStr, ':'); idx >= 0 {
		cpStr = cpStr[:idx]
	}
	cp, err := strconv.Atoi(cpStr)
	if err != nil || cp <= 0 || cp > 0x10FFFF {
		return nil
	}

	mod := 1
	if len(parts) >= 2 {
		modField := parts[1]
		// Check for release event type (:3)
		if idx := strings.IndexByte(modField, ':'); idx >= 0 {
			if evtStr := modField[idx+1:]; evtStr == "3" {
				return nil // drop release events
			}
		}
		if m := parseModifierValue(modField); m > 0 {
			mod = m
		}
	}

	hasCtrl := ((mod - 1) & 4) != 0
	hasAlt := ((mod - 1) & 2) != 0
	hasShift := ((mod - 1) & 1) != 0

	var ch []byte
	switch {
	case cp == '\t' && hasShift:
		ch = []byte("\x1b[Z")
	case hasCtrl && cp >= 'a' && cp <= 'z':
		ch = []byte{byte(cp - 'a' + 1)}
	case hasCtrl && cp >= 'A' && cp <= 'Z':
		ch = []byte{byte(cp - 'A' + 1)}
	case hasCtrl && cp == ' ':
		ch = []byte{0}
	case cp == 0x1b:
		ch = []byte{0x1b}
	case cp == '\r' || cp == '\n' || cp == '\t' || cp == 0x7f:
		ch = []byte{byte(cp)}
	case cp < 128:
		ch = []byte{byte(cp)}
	default:
		// Unicode codepoint — encode as UTF-8
		ch = []byte(string(rune(cp)))
	}

	if hasAlt {
		ch = append([]byte{0x1b}, ch...)
	}

	return ch
}

func decodeASCIICommandCodepoint(cp int) (byte, bool) {
	switch {
	case cp == 0x1b || cp == '\r' || cp == '\n' || cp == '\t':
		return byte(cp), true
	case cp >= 0x20 && cp <= 0x7e:
		return byte(cp), true
	default:
		return 0, false
	}
}

func parseMouseEvent(seq []byte) (mouseEvent, bool) {
	if len(seq) < 6 || seq[0] != 0x1b || seq[1] != '[' {
		return mouseEvent{}, false
	}

	if seq[2] == 'M' {
		cb := int(seq[3]) - 32
		x := int(seq[4]) - 32
		y := int(seq[5]) - 32
		if cb < 0 || x < 1 || y < 1 {
			return mouseEvent{}, false
		}
		return mouseEvent{
			x:      x,
			y:      y,
			button: cb & 0x03,
			press:  true,
			motion: cb&0x20 != 0,
			wheel:  cb&0x40 != 0,
		}, true
	}

	if seq[2] != '<' {
		return mouseEvent{}, false
	}

	final := seq[len(seq)-1]
	if final != 'M' && final != 'm' {
		return mouseEvent{}, false
	}

	body := string(seq[3 : len(seq)-1])
	parts := strings.Split(body, ";")
	if len(parts) != 3 {
		return mouseEvent{}, false
	}

	cb, err := strconv.Atoi(parts[0])
	if err != nil {
		return mouseEvent{}, false
	}
	x, err := strconv.Atoi(parts[1])
	if err != nil {
		return mouseEvent{}, false
	}
	y, err := strconv.Atoi(parts[2])
	if err != nil || x < 1 || y < 1 {
		return mouseEvent{}, false
	}

	return mouseEvent{
		x:      x,
		y:      y,
		button: cb & 0x03,
		press:  final == 'M',
		motion: cb&0x20 != 0,
		wheel:  cb&0x40 != 0,
	}, true
}
