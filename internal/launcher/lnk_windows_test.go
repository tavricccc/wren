package launcher

import (
	"encoding/binary"
	"testing"
	"unicode/utf16"
)

// envLnk is a link as Windows' own shortcuts are: an ID list, strings, no
// local path, and the target with environment variables.
func envLnk(target string) []byte {
	le := binary.LittleEndian
	b := make([]byte, 0x4C)
	le.PutUint32(b, 0x4C)
	le.PutUint32(b[0x14:], lnkHasIDList|0x4|0x20|lnkIsUnicode)
	b = append(b, 3, 0, 9, 9, 9) // ID list
	for _, s := range []string{"name", "/args"} {
		u := utf16.Encode([]rune(s))
		b = le.AppendUint16(b, uint16(len(u)))
		for _, c := range u {
			b = le.AppendUint16(b, c)
		}
	}
	b = le.AppendUint32(b, 12) // some other block first
	b = le.AppendUint32(b, 0xA0000005)
	b = le.AppendUint32(b, 0)
	env := make([]byte, lnkEnvBlockSize)
	le.PutUint32(env, lnkEnvBlockSize)
	le.PutUint32(env[4:], lnkEnvBlock)
	for i, c := range utf16.Encode([]rune(target)) {
		le.PutUint16(env[8+260+2*i:], c)
	}
	return append(append(b, env...), 0, 0, 0, 0)
}

func TestLnkTargetFromEnvironmentBlock(t *testing.T) {
	const want = `%windir%\system32\mstsc.exe`
	b := envLnk(want)
	if got := parseLnkTarget(b); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	for n := range b { // cut short anywhere, it must not panic
		parseLnkTarget(b[:n])
	}
}
