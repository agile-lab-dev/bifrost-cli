package runtime

import (
	"bytes"
	"regexp"
	"unicode/utf8"
)

// hugeParam matches a CSI parameter above 99999, which vt10x would overflow on
// or loop over.
var hugeParam = regexp.MustCompile(`0*[1-9][0-9]{5,}`)

// vtStreamNormalizer preserves incomplete CSI sequences and characters across
// PTY reads before applying the compatibility rewrites that vt10x still needs.
type vtStreamNormalizer struct {
	pending []byte
}

// Normalize returns PTY output with malformed, unsupported or incompatible
// terminal sequences removed or rewritten, preserving partial CSI sequences and
// UTF-8 characters between calls.
func (n *vtStreamNormalizer) Normalize(data []byte) []byte {
	if len(n.pending) > 0 {
		combined := make([]byte, 0, len(n.pending)+len(data))
		combined = append(combined, n.pending...)
		combined = append(combined, data...)
		data = combined
		n.pending = nil
	}

	if len(data) == 0 {
		return nil
	}

	result := make([]byte, 0, len(data)+32)
	for i := 0; i < len(data); {
		if data[i] != 0x1b {
			if !utf8.FullRune(data[i:]) {
				n.pending = bytes.Clone(data[i:])
				break
			}
			r, size := utf8.DecodeRune(data[i:])
			// vt10x skips invalid bytes, even inside a sequence.
			if r != utf8.RuneError || size > 1 {
				result = append(result, data[i:i+size]...)
			}
			i += size
			continue
		}

		if i+1 == len(data) {
			n.pending = bytes.Clone(data[i:])
			break
		}
		if next := data[i+1]; next != '[' {
			// vt10x keeps an ESC open across control characters and invalid
			// bytes, so it could join the text that follows into a sequence.
			if next < 0x20 || next >= 0x7f {
				i++
				continue
			}
			result = append(result, data[i:i+2]...)
			i += 2
			continue
		}

		end := i + 2
		for end < len(data) && data[end] < 0x40 && data[end] != 0x1b {
			end++
		}
		if end == len(data) {
			n.pending = bytes.Clone(data[i:])
			break
		}
		result = appendCSI(result, data[i+2:end], data[end])
		i = end
		if isCSIFinal(data[end]) {
			i++
		}
	}

	return result
}

// isCSIFinal reports whether b ends a CSI sequence. Any other byte from 0x40 up,
// and ESC, interrupts it.
func isCSIFinal(b byte) bool {
	return b >= 0x40 && b < 0x7f
}

// appendCSI appends the CSI sequence with the given body and last byte to result
// in a form vt10x understands, or drops it. Control characters inside the
// sequence act before it, as in a terminal.
func appendCSI(result, body []byte, last byte) []byte {
	params := make([]byte, 0, len(body))
	for _, b := range body {
		if b < 0x20 {
			result = append(result, b)
		} else {
			params = append(params, b)
		}
	}
	if !isCSIFinal(last) || shouldDropCSI(params, last) {
		return result
	}

	params = hugeParam.ReplaceAll(params, []byte("99999"))
	if last == 'm' && (bytes.ContainsRune(params, ':') || bytes.Contains(params, []byte("58"))) {
		var keep bool
		if params, keep = rewriteSGRParams(params); !keep {
			return result
		}
	}
	result = append(result, 0x1b, '[')
	result = append(result, params...)
	return append(result, last)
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
// reaches vt10x. Three categories are filtered:
//
//  1. Sequences with '>', '<', or '=' as the first parameter byte. These are
//     private-use extensions (Kitty keyboard protocol, DA2 responses, etc.)
//     that vt10x's CSI parser conflates with standard sequences.
//
//  2. '?'-prefixed sequences whose final byte is 'u'. The Kitty keyboard
//     query (\x1b[?u) would otherwise be dispatched as DECRC (cursor restore)
//     because vt10x's 'u' handler does not check the private flag.
//
//  3. Sequences with an intermediate byte (0x20-0x2f), or a private byte after
//     the first. vt10x ignores the difference and runs another command, and
//     panics on a negative parameter such as \x1b[-1P.
//
// Regular '?'-prefixed sequences (\x1b[?1049h, \x1b[?25l, etc.) are NOT
// filtered — vt10x handles those correctly via its priv flag.
func shouldDropCSI(params []byte, finalByte byte) bool {
	if len(params) == 0 {
		return false
	}
	if bytes.ContainsFunc(params, func(r rune) bool { return r < '0' }) || bytes.ContainsAny(params[1:], "<=>?") {
		return true
	}
	switch params[0] {
	case '>', '<', '=':
		return true
	case '?':
		return finalByte == 'u'
	}
	return false
}
