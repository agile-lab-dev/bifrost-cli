//go:build !windows

package runtime

import "github.com/maximhq/vt10x"

const hostTrackedVTModeMask = vt10x.ModeMouseMask | vt10x.ModeMouseSgr | vt10x.ModeFocus

// extractCursorShape scans data for the last DECSCUSR sequence (\x1b[N SP q)
// and returns the cursor shape value (0-6). Returns -1 if none found.
// DECSCUSR: 0=default, 1=blinking block, 2=steady block, 3=blinking underline,
// 4=steady underline, 5=blinking bar, 6=steady bar.
func extractCursorShape(data []byte) int32 {
	shape := int32(-1)
	for i := 0; i+1 < len(data); i++ {
		if data[i] != 0x1b || data[i+1] != '[' {
			continue
		}
		j := i + 2
		// Collect parameter + intermediate bytes (< 0x40)
		for j < len(data) && data[j] < 0x40 && data[j] != 0x1b {
			j++
		}
		if j >= len(data) {
			break
		}
		if data[j] == 0x1b { // interrupted: another sequence starts here
			i = j - 1
			continue
		}
		params := data[i+2 : j]
		final := data[j]
		// DECSCUSR: CSI Ps SP q — params end with space (0x20), final is 'q'
		if final == 'q' && len(params) >= 2 && params[len(params)-1] == ' ' {
			// Parse the digit(s) before the space
			numPart := params[:len(params)-1]
			if len(numPart) == 1 && numPart[0] >= '0' && numPart[0] <= '6' {
				shape = int32(numPart[0] - '0')
			}
		}
		i = j
	}
	return shape
}

// lastCursorShowIndex returns the byte index of the last \x1b[?25h in data,
// or -1 if not found. Used to split vt10x writes so we can capture cursor
// position at the exact moment the child shows the cursor.
func lastCursorShowIndex(data []byte) int {
	result := -1
	for i := 0; i+5 < len(data); i++ {
		if data[i] == 0x1b && data[i+1] == '[' && data[i+2] == '?' &&
			data[i+3] == '2' && data[i+4] == '5' && data[i+5] == 'h' {
			result = i
			i += 5
		}
	}
	return result
}
