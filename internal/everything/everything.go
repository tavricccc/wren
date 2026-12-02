// Package everything queries voidtools Everything through its SDK DLL
// (Everything64.dll, MIT), shipped next to wingo.exe.
package everything

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Hit is one file or folder.
type Hit struct {
	Path   string
	Folder bool
}

var (
	mu   sync.Mutex // the SDK keeps global state
	dll  *windows.LazyDLL
	load sync.Once
)

// ErrNotRunning means Everything is not running (or not installed).
var ErrNotRunning = errors.New("Everything 沒有在執行")

const (
	errorIPC              = 2
	requestFullPath       = 0x00000004
	sortDateModifiedDesc  = 14 // EVERYTHING_SORT_DATE_MODIFIED_DESCENDING
	sortDateRunDescending = 26
)

func lib() *windows.LazyDLL {
	load.Do(func() {
		dir := "."
		if exe, err := os.Executable(); err == nil {
			dir = filepath.Dir(exe)
		}
		dll = windows.NewLazyDLL(filepath.Join(dir, "Everything64.dll"))
	})
	return dll
}

// Search returns up to max hits for an Everything query, most recently
// modified first.
func Search(query string, max int) ([]Hit, error) {
	d := lib()
	if err := d.Load(); err != nil {
		return nil, err
	}
	mu.Lock()
	defer mu.Unlock()
	q, err := windows.UTF16PtrFromString(query)
	if err != nil {
		return nil, err
	}
	d.NewProc("Everything_SetSearchW").Call(uintptr(unsafe.Pointer(q)))
	d.NewProc("Everything_SetMax").Call(uintptr(max))
	d.NewProc("Everything_SetRequestFlags").Call(requestFullPath)
	d.NewProc("Everything_SetSort").Call(sortDateModifiedDesc)
	if r, _, _ := d.NewProc("Everything_QueryW").Call(1); r == 0 {
		code, _, _ := d.NewProc("Everything_GetLastError").Call()
		if code == errorIPC {
			return nil, ErrNotRunning
		}
		return nil, errors.New("Everything query failed")
	}
	n, _, _ := d.NewProc("Everything_GetNumResults").Call()
	buf := make([]uint16, windows.MAX_LONG_PATH)
	out := make([]Hit, 0, n)
	for i := uintptr(0); i < n; i++ {
		l, _, _ := d.NewProc("Everything_GetResultFullPathNameW").Call(i, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		if l == 0 {
			continue
		}
		f, _, _ := d.NewProc("Everything_IsFolderResult").Call(i)
		out = append(out, Hit{Path: windows.UTF16ToString(buf[:l]), Folder: f != 0})
	}
	return out, nil
}
