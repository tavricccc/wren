package launcher

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

// shortcut is a Start menu .lnk: its file name (often English while
// Explorer shows a translation) and the program it starts.
type shortcut struct {
	stem, display, target string
}

var (
	shlwapi                  = windows.NewLazySystemDLL("shlwapi.dll")
	procSHLoadIndirectString = shlwapi.NewProc("SHLoadIndirectString")
)

// startMenuShortcuts walks the user's and the common Programs folders.
func startMenuShortcuts() []shortcut {
	var out []shortcut
	for _, id := range []*windows.KNOWNFOLDERID{windows.FOLDERID_Programs, windows.FOLDERID_CommonPrograms} {
		root, err := windows.KnownFolderPath(id, 0)
		if err != nil {
			continue
		}
		localized := map[string]map[string]string{} // dir → file → display
		filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.EqualFold(filepath.Ext(p), ".lnk") {
				return nil
			}
			dir := filepath.Dir(p)
			names, ok := localized[dir]
			if !ok {
				names = desktopININames(filepath.Join(dir, "desktop.ini"))
				localized[dir] = names
			}
			file := filepath.Base(p)
			s := shortcut{stem: strings.TrimSuffix(file, filepath.Ext(file)), target: lnkTarget(p)}
			s.display = names[strings.ToLower(file)]
			out = append(out, s)
			return nil
		})
	}
	return out
}

// desktopININames reads [LocalizedFileNames] and resolves each value
// (often "@%SystemRoot%\system32\shell32.dll,-22067").
func desktopININames(path string) map[string]string {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	text := decodeINI(b)
	out := map[string]string{}
	in := false
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			in = strings.EqualFold(line, "[LocalizedFileNames]")
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !in || !ok {
			continue
		}
		if name := indirect(strings.TrimSpace(v)); name != "" {
			out[strings.ToLower(strings.TrimSpace(k))] = name
		}
	}
	return out
}

func decodeINI(b []byte) string {
	if len(b) >= 2 && b[0] == 0xFF && b[1] == 0xFE {
		u := make([]uint16, (len(b)-2)/2)
		for i := range u {
			u[i] = binary.LittleEndian.Uint16(b[2+2*i:])
		}
		return string(utf16.Decode(u))
	}
	return strings.TrimPrefix(string(b), "\xEF\xBB\xBF")
}

func indirect(s string) string {
	if !strings.HasPrefix(s, "@") {
		return s
	}
	src, err := windows.UTF16PtrFromString(s)
	if err != nil {
		return ""
	}
	buf := make([]uint16, 512)
	if r, _, _ := procSHLoadIndirectString.Call(uintptr(unsafe.Pointer(src)), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0); r != 0 {
		return ""
	}
	return windows.UTF16ToString(buf)
}

// lnkTarget reads the target path of a shell link (MS-SHLLINK), or "" for
// links without one (advertised MSI shortcuts, URLs…). Windows' own
// shortcuts (mstsc, magnify…) have no local path, only one with
// environment variables, such as %windir%\system32\mstsc.exe.
func lnkTarget(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return parseLnkTarget(b)
}

const (
	lnkHasIDList    = 0x1
	lnkHasLinkInfo  = 0x2
	lnkIsUnicode    = 0x80
	lnkEnvBlock     = 0xA0000001 // EnvironmentVariableDataBlock
	lnkEnvBlockSize = 0x314
)

func parseLnkTarget(b []byte) string {
	if len(b) < 0x4C || binary.LittleEndian.Uint32(b) != 0x4C {
		return ""
	}
	flags := binary.LittleEndian.Uint32(b[0x14:])
	b = b[0x4C:]
	// skip drops the next n bytes, and reports whether there were as many.
	skip := func(n int) bool {
		if n < 0 || n > len(b) {
			return false
		}
		b = b[n:]
		return true
	}
	if flags&lnkHasIDList != 0 {
		if len(b) < 2 || !skip(2+int(binary.LittleEndian.Uint16(b))) {
			return ""
		}
	}
	if flags&lnkHasLinkInfo != 0 {
		if len(b) < 4 {
			return ""
		}
		info := b
		size := int(binary.LittleEndian.Uint32(b))
		if !skip(size) {
			return ""
		}
		if p := linkInfoPath(info[:size]); p != "" {
			return p
		}
	}
	// name, relative path, working directory, arguments, icon location
	for flag := uint32(0x4); flag <= 0x40; flag <<= 1 {
		if flags&flag == 0 {
			continue
		}
		if len(b) < 2 {
			return ""
		}
		n := int(binary.LittleEndian.Uint16(b))
		if flags&lnkIsUnicode != 0 {
			n *= 2
		}
		if !skip(2 + n) {
			return ""
		}
	}
	for len(b) >= 8 {
		size := int(binary.LittleEndian.Uint32(b))
		if size < 8 || size > len(b) {
			break
		}
		if binary.LittleEndian.Uint32(b[4:]) == lnkEnvBlock && size >= lnkEnvBlockSize {
			return utf16At(b[8+260 : lnkEnvBlockSize]) // after the ANSI copy
		}
		b = b[size:]
	}
	return ""
}

// linkInfoPath is the local path in a LinkInfo structure, or "".
func linkInfoPath(li []byte) string {
	if len(li) < 28 {
		return ""
	}
	if header := binary.LittleEndian.Uint32(li[4:]); header >= 0x24 && len(li) >= 0x24 {
		if o := int(binary.LittleEndian.Uint32(li[28:])); o > 0 && o < len(li) {
			return utf16At(li[o:])
		}
	}
	o := int(binary.LittleEndian.Uint32(li[16:]))
	if o <= 0 || o >= len(li) {
		return ""
	}
	s, _, _ := strings.Cut(string(li[o:]), "\x00")
	return s // ANSI; program paths are nearly always ASCII
}

// utf16At decodes the NUL-terminated UTF-16 string b starts with.
func utf16At(b []byte) string {
	var u []uint16
	for i := 0; i+1 < len(b); i += 2 {
		c := binary.LittleEndian.Uint16(b[i:])
		if c == 0 {
			break
		}
		u = append(u, c)
	}
	return string(utf16.Decode(u))
}
