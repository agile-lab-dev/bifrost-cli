package runtime

import "bytes"

// vtStreamNormalizer preserves incomplete CSI sequences across PTY reads before
// applying the SGR compatibility rewrite that vt10x still needs.
type vtStreamNormalizer struct {
	pendingCSI []byte
}

// Normalize returns PTY output with unsupported or incompatible terminal
// sequences removed or rewritten, preserving partial CSI sequences between
// calls.
func (n *vtStreamNormalizer) Normalize(data []byte) []byte {
	if len(n.pendingCSI) > 0 {
		combined := make([]byte, 0, len(n.pendingCSI)+len(data))
		combined = append(combined, n.pendingCSI...)
		combined = append(combined, data...)
		data = combined
		n.pendingCSI = nil
	}

	if len(data) == 0 {
		return nil
	}

	result := make([]byte, 0, len(data)+32)
	for i := 0; i < len(data); {
		if data[i] == 0x1b {
			if i+1 >= len(data) {
				n.pendingCSI = append(n.pendingCSI[:0], data[i:]...)
				break
			}
			if data[i+1] == '[' {
				start := i
				j := i + 2
				for j < len(data) && data[j] < 0x40 {
					j++
				}
				if j >= len(data) {
					n.pendingCSI = append(n.pendingCSI[:0], data[start:]...)
					break
				}
				// Drop CSI sequences that vt10x would misinterpret.
				// Sequences with intermediate bytes (>, <, =) are private-use
				// extensions (e.g. Kitty keyboard \x1b[>1u) that vt10x's CSI
				// parser misroutes. Also drop ?-prefixed sequences ending in
				// 'u' (\x1b[?u — Kitty keyboard query) which vt10x wrongly
				// dispatches as DECRC (cursor restore), corrupting cursor state.
				switch {
				case shouldDropCSI(data[i+2:j], data[j]):
					// silently drop — vt10x would misinterpret
				case data[j] == 'm' && (bytes.ContainsRune(data[i+2:j], ':') || bytes.Contains(data[i+2:j], []byte("58"))):
					if params, keep := rewriteSGRParams(data[i+2 : j]); keep {
						result = append(result, 0x1b, '[')
						result = append(result, params...)
						result = append(result, 'm')
					}
				default:
					result = append(result, data[start:j+1]...)
				}
				i = j + 1
				continue
			}
		}

		result = append(result, data[i])
		i++
	}

	return result
}

// extractCursorVisible scans data for the last cursor visibility toggle
// (\x1b[?25h or \x1b[?25l). Returns 1 for show, 0 for hide, -1 if none found.
func extractCursorVisible(data []byte) int32 {
	vis := int32(-1)
	for i := 0; i+5 < len(data); i++ {
		if data[i] != 0x1b || data[i+1] != '[' || data[i+2] != '?' ||
			data[i+3] != '2' || data[i+4] != '5' {
			continue
		}
		switch data[i+5] {
		case 'h':
			vis = 1
			i += 5
		case 'l':
			vis = 0
			i += 5
		}
	}
	return vis
}

// shouldDropCSI decides whether a CSI sequence should be stripped before it
// reaches vt10x. Two categories are filtered:
//
//  1. Sequences with '>', '<', or '=' as the first parameter byte. These are
//     private-use extensions (Kitty keyboard protocol, DA2 responses, etc.)
//     that vt10x's CSI parser conflates with standard sequences.
//
//  2. '?'-prefixed sequences whose final byte is 'u'. The Kitty keyboard
//     query (\x1b[?u) would otherwise be dispatched as DECRC (cursor restore)
//     because vt10x's 'u' handler does not check the private flag.
//
// Regular '?'-prefixed sequences (\x1b[?1049h, \x1b[?25l, etc.) are NOT
// filtered — vt10x handles those correctly via its priv flag.
func shouldDropCSI(params []byte, finalByte byte) bool {
	if len(params) == 0 {
		return false
	}
	switch params[0] {
	case '>', '<', '=':
		return true
	case '?':
		return finalByte == 'u'
	}
	return false
}
