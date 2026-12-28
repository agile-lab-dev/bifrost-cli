package runtime

import (
	"testing"

	"github.com/maximhq/vt10x"
)

func TestVTStreamNormalizerRewritesSGR(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "no colons passthrough",
			input: "\x1b[38;2;100;150;200m",
			want:  "\x1b[38;2;100;150;200m",
		},
		{
			name:  "curly underline rewritten to basic",
			input: "\x1b[4:3m",
			want:  "\x1b[4m",
		},
		{
			name:  "colon fg true-color with colorspace",
			input: "\x1b[38:2:0:100:150:200m",
			want:  "\x1b[38;2;100;150;200m",
		},
		{
			name:  "colon fg true-color without colorspace",
			input: "\x1b[38:2:100:150:200m",
			want:  "\x1b[38;2;100;150;200m",
		},
		{
			name:  "colon bg 256-color",
			input: "\x1b[48:5:208m",
			want:  "\x1b[48;5;208m",
		},
		{
			name:  "underline color dropped",
			input: "\x1b[58:2:0:255:0:0m",
			want:  "",
		},
		{
			name:  "mixed colon and semicolon params",
			input: "\x1b[4:3;38;2;100;150;200m",
			want:  "\x1b[4;38;2;100;150;200m",
		},
		{
			name:  "plain text unmodified",
			input: "hello world",
			want:  "hello world",
		},
		{
			name:  "non-SGR CSI with colon unmodified",
			input: "\x1b[?2026h",
			want:  "\x1b[?2026h",
		},
		{
			name:  "colon fg true-color with empty colorspace",
			input: "\x1b[38:2::100:150:200m",
			want:  "\x1b[38;2;100;150;200m",
		},
		{
			name:  "semicolon underline true-color dropped",
			input: "a\x1b[58;2;255;0;0mb",
			want:  "ab",
		},
		{
			name:  "semicolon underline 256-color dropped",
			input: "a\x1b[58;5;1mb",
			want:  "ab",
		},
		{
			name:  "underline color dropped between other params",
			input: "\x1b[1;58;5;1;31m",
			want:  "\x1b[1;31m",
		},
		{
			name:  "truncated underline color dropped",
			input: "\x1b[58;2;255m",
			want:  "",
		},
		{
			name:  "empty param beside underline color stays a reset",
			input: "\x1b[;58:5:1m",
			want:  "\x1b[m",
		},
		{
			name:  "empty param beside semicolon underline color stays a reset",
			input: "\x1b[;58;5;1m",
			want:  "\x1b[m",
		},
		{
			name:  "58 as a fg 256-color survives",
			input: "\x1b[38;5;58m",
			want:  "\x1b[38;5;58m",
		},
		{
			name:  "58 as true-color components survives",
			input: "\x1b[38;2;58;58;58;48;2;58;5;1m",
			want:  "\x1b[38;2;58;58;58;48;2;58;5;1m",
		},
		{
			name:  "58 as a bg 256-color survives a colon rewrite",
			input: "\x1b[4:3;48;5;58m",
			want:  "\x1b[4;48;5;58m",
		},
		{
			name:  "negative parameter dropped",
			input: "a\x1b[-1Pb",
			want:  "ab",
		},
		{
			name:  "huge parameter clamped",
			input: "\x1b[9223372036854775807P\x1b[1;0999999999999I",
			want:  "\x1b[99999P\x1b[1;99999I",
		},
		{
			name:  "leading zeros are not huge",
			input: "\x1b[0000001P",
			want:  "\x1b[0000001P",
		},
		{
			name:  "SGR with an intermediate byte dropped",
			input: "a\x1b[: mb",
			want:  "ab",
		},
		{
			name:  "private byte after the first dropped",
			input: "\x1b[58;5;?;0m",
			want:  "",
		},
		{
			name:  "incomplete colors dropped",
			input: "\x1b[1;38:;48:5;48:2:1m",
			want:  "\x1b[1m",
		},
		{
			name:  "interrupted CSI dropped",
			input: "\x1b[1\x1b[-1P\x1b[4:3m",
			want:  "\x1b[4m",
		},
		{
			name:  "dropped CSI does not join the ESC before it",
			input: "\x1b\x1b[>m[0m",
			want:  "[0m",
		},
		{
			name:  "ESC before a control character dropped",
			input: "\x1b\n[-1P",
			want:  "\n[-1P",
		},
		{
			name:  "control character inside a CSI kept",
			input: "\x1b[3\n1m",
			want:  "\n\x1b[31m",
		},
		{
			name:  "non-ASCII ends a CSI",
			input: "\x1b[1ĭ1P",
			want:  "ĭ1P",
		},
		{
			name:  "invalid UTF-8 dropped",
			input: "a\xff\x1b[\xff-1P",
			want:  "a-1P",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var normalizer vtStreamNormalizer
			got := string(normalizer.Normalize([]byte(tc.input)))
			if got != tc.want {
				t.Fatalf("Normalize(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}

// TestUnderlineColorKeepsCellStyle verifies underline colour neither resets nor
// restyles the text after it.
func TestUnderlineColorKeepsCellStyle(t *testing.T) {
	t.Parallel()

	for _, sequence := range []string{"\x1b[58:2::255:0:0m", "\x1b[58:5:1m", "\x1b[58;2;255;0;0m", "\x1b[58;5;1m"} {
		term := vt10x.New(vt10x.WithSize(4, 1))
		var normalizer vtStreamNormalizer

		writeReplayChunk(t, term, &normalizer, "\x1b[1;31mA"+sequence+"B\x1b[38;5;58mC")
		styled, after := term.Cell(0, 0), term.Cell(1, 0)
		if styled.Mode == 0 || styled.FG == vt10x.DefaultFG {
			t.Fatalf("first cell is not bold red: %+v", styled)
		}
		if after.Mode != styled.Mode || after.FG != styled.FG || after.BG != styled.BG {
			t.Errorf("after %q: mode=%d fg=%d bg=%d, want mode=%d fg=%d bg=%d",
				sequence, after.Mode, after.FG, after.BG, styled.Mode, styled.FG, styled.BG)
		}
		if got := term.Cell(2, 0).FG; got != vt10x.Color(58) {
			t.Errorf("38;5;58 foreground = %d, want 58", got)
		}
	}
}

// TestVTStreamNormalizerJoinsSplitRunes verifies a character cut by a read is
// neither lost nor changed.
func TestVTStreamNormalizerJoinsSplitRunes(t *testing.T) {
	t.Parallel()

	const text = "aé│界🙂b"
	var normalizer vtStreamNormalizer
	var got []byte
	for i := range len(text) {
		got = append(got, normalizer.Normalize([]byte{text[i]})...)
	}
	if string(got) != text {
		t.Fatalf("Normalize(%q) one byte at a time = %q", text, got)
	}
}
