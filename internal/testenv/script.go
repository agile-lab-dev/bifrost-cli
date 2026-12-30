package testenv

import (
	"encoding/base64"
	"encoding/binary"
	"strings"
	"testing"
	"unicode/utf16"
)

// Script returns what a credential command runs: the script of the encoded
// PowerShell form that Windows gets, and any other command as it is.
func Script(t testing.TB, command string) string {
	t.Helper()
	_, encoded, ok := strings.Cut(command, " -EncodedCommand ")
	if !ok {
		return command
	}
	body, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(body)%2 != 0 {
		t.Fatalf("decode %q: %d bytes, %v", command, len(body), err)
	}
	units := make([]uint16, len(body)/2)
	for i := range units {
		units[i] = binary.LittleEndian.Uint16(body[i*2:])
	}
	return string(utf16.Decode(units))
}
