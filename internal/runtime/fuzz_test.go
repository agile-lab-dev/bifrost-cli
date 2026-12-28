package runtime

import (
	"bytes"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// streamSeeds are terminal output samples shared by the stream fuzz targets.
var streamSeeds = []string{
	"plain text\r\n",
	"\x1b[1;31mred\x1b[58:2::255:0:0mstill red\x1b[0m\r\n",
	"\x1b[58:5:1m\x1b[58;2;255;0;0m\x1b[38;5;58m\x1b[4:3mx\x1b[m",
	"\x1b[38:2:0:100:150:200m\x1b[48:5:12my\x1b[58;5;1;0m",
	"\x1b[>1u\x1b[<u\x1b[?u\x1b[=c\x1b[?1049h\x1b[?25l\x1b[2 q\x1b[?25h",
	"\x1b]0;title\x07\x1b(0lqk\x1b(B\x1b7\x1b[2;4r\x1b[H\x1b[2J\x1b8\x1bM\x1bc",
	"a\nb\nc\nd\ne\nf\ng\nh\ni\nj\n\n\n\n\n\n\n\n\n\nk\nl\nm\nn\no\n",
	"ab\x1b[2D\x1b[1P",
	"ab\x1b[2D\x1b[1@",
	"ab\x1b[2X\x1b[L\x1b[M\x1b[2S\x1b[2T\x1b[3I\x1b[Z\x1b[1K\x1b[10d",
	"cut \x1b[38;2;1",
	"ab\x1b[2D\x1b[-1P\x1b[-1@\x1b[9223372036854775807P\x1b[9223372036854775807@",
	"\x1b[999999999999I\x1b[999999999999Z",
	"é│界🙂",
}

// cut splits data into reads of the sizes in sizes, then the rest, and hands
// each to read in one buffer that is reused, as the PTY loop does.
func cut(data, sizes []byte, read func([]byte)) {
	buf := make([]byte, len(data))
	for _, size := range sizes {
		n := copy(buf[:min(int(size), len(data))], data)
		read(buf[:n])
		data = data[n:]
	}
	read(buf[:copy(buf, data)])
}

// number is the value of an SGR parameter, or -1 when it is not a number.
func number(param string) int {
	n, err := strconv.Atoi(param)
	if err != nil {
		return -1
	}
	return n
}

// sgrCodes returns the parameters of an SGR sequence that act on their own: all
// but the arguments of a semicolon-form 38, 48 or 58.
func sgrCodes(params string) []string {
	parts := strings.Split(params, ";")
	var codes []string
	for i := 0; i < len(parts); i++ {
		codes = append(codes, parts[i])
		if code := number(parts[i]); (code != 38 && code != 48 && code != 58) || i+1 == len(parts) {
			continue
		}
		switch number(parts[i+1]) {
		case 5:
			i += 2
		case 2:
			i += 4
		}
	}
	return codes
}

// hasReset reports whether the SGR parameters reset the attributes.
func hasReset(params string) bool {
	return slices.ContainsFunc(sgrCodes(params), func(param string) bool {
		code, _, _ := strings.Cut(param, ":")
		return code == "" || number(code) == 0
	})
}

// sgrResets counts the SGR sequences in data that reset the attributes, reading
// data as a terminal does: ESC restarts a sequence, other control characters
// leave it open, and a private or intermediate byte makes it something else.
func sgrResets(data []byte) int {
	resets := 0
	for i := 0; i+1 < len(data); i++ {
		if data[i] != 0x1b || data[i+1] != '[' {
			continue
		}
		var params []byte
		j := i + 2
		for ; j < len(data) && data[j] != 0x1b && data[j] < 0x40; j++ {
			if data[j] >= 0x20 {
				params = append(params, data[j])
			}
		}
		if j == len(data) {
			break
		}
		if data[j] == 0x1b {
			i = j - 1
			continue
		}
		sgr := data[j] == 'm' && len(bytes.Trim(params, "0123456789:;")) == 0
		if sgr && hasReset(string(params)) {
			resets++
		}
		i = j
	}
	return resets
}

// FuzzNormalize checks that the output does not depend on how the input is cut
// into reads, and holds no reset the input did not.
func FuzzNormalize(f *testing.F) {
	for _, seed := range streamSeeds {
		f.Add([]byte(seed), []byte{})
		f.Add([]byte(seed), []byte{1, 1, 1, 0, 2, 3, 5, 8, 13})
	}
	f.Fuzz(func(t *testing.T, data, sizes []byte) {
		var atOnce, inReads vtStreamNormalizer
		want := atOnce.Normalize(slices.Clone(data))
		var got []byte
		cut(data, sizes, func(read []byte) { got = append(got, inReads.Normalize(read)...) })
		if !bytes.Equal(got, want) {
			t.Errorf("Normalize(%q) in reads of %v = %q, at once %q", data, sizes, got, want)
		}
		if had, has := sgrResets(data), sgrResets(want); has > had {
			t.Errorf("Normalize(%q) = %q: %d resets from %d", data, want, has, had)
		}
	})
}

// FuzzRewriteSGRParams checks that the rewrite invents no reset, never grows,
// and leaves no underline colour and no colon outside the arguments of 38 and
// 48, which it copies.
func FuzzRewriteSGRParams(f *testing.F) {
	for _, seed := range []string{
		"", "0", "1;31", "58:2::255:0:0", "58:5:1", "58;2;255;0;0", "58;5;1", "58;2;1", "38;5;58",
		"38:2::100:150:200", "38:2:100:150:200", "48:5:12", "4:3", "4:0", ":1", "38;2;58;58;58;58:5:1",
		"38:9;5;58", "58:2;255;0;0",
	} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, params []byte) {
		out, keep := rewriteSGRParams(slices.Clone(params))
		if !keep {
			if len(out) != 0 {
				t.Errorf("rewriteSGRParams(%q) = %q, dropped", params, out)
			}
			return
		}
		if len(out) > len(params) {
			t.Errorf("rewriteSGRParams(%q) = %q, longer than the input", params, out)
		}
		if hasReset(string(out)) && !hasReset(string(params)) {
			t.Errorf("rewriteSGRParams(%q) = %q, a reset the input did not hold", params, out)
		}
		for _, param := range sgrCodes(string(out)) {
			code, _, colon := strings.Cut(param, ":")
			if colon || number(code) == 58 {
				t.Errorf("rewriteSGRParams(%q) = %q, keeps %q", params, out, param)
			}
		}
	})
}
