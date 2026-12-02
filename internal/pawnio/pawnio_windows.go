// Package pawnio runs PawnIO modules (https://pawnio.eu) through
// PawnIOLib.dll, which the PawnIO installer puts in Program Files.
// Opening the driver needs administrator rights.
package pawnio

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	ErrNotInstalled = errors.New("pawnio: PawnIO is not installed")

	lib                                     *windows.DLL
	procOpen, procLoad, procExec, procClose *windows.Proc
)

func load() error {
	if lib != nil {
		return nil
	}
	path := filepath.Join(os.Getenv("ProgramFiles"), "PawnIO", "PawnIOLib.dll")
	d, err := windows.LoadDLL(path)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrNotInstalled, err)
	}
	for _, p := range []struct {
		dst  **windows.Proc
		name string
	}{{&procOpen, "pawnio_open"}, {&procLoad, "pawnio_load"}, {&procExec, "pawnio_execute"}, {&procClose, "pawnio_close"}} {
		if *p.dst, err = d.FindProc(p.name); err != nil {
			return err
		}
	}
	lib = d
	return nil
}

// Module is one loaded module on its own driver handle.
type Module struct{ h windows.Handle }

// Load opens the driver and loads a signed module blob.
func Load(blob []byte) (*Module, error) {
	if err := load(); err != nil {
		return nil, err
	}
	m := &Module{}
	if hr, _, _ := procOpen.Call(uintptr(unsafe.Pointer(&m.h))); hr != 0 {
		return nil, fmt.Errorf("pawnio_open: %#x", uint32(hr))
	}
	if hr, _, _ := procLoad.Call(uintptr(m.h), uintptr(unsafe.Pointer(&blob[0])), uintptr(len(blob))); hr != 0 {
		m.Close()
		return nil, fmt.Errorf("pawnio_load: %#x", uint32(hr))
	}
	return m, nil
}

// Exec calls an ioctl of the module.
func (m *Module) Exec(name string, in []uint64, outN int) ([]uint64, error) {
	n, err := windows.BytePtrFromString(name)
	if err != nil {
		return nil, err
	}
	out := make([]uint64, max(outN, 1))
	var inP *uint64
	if len(in) > 0 {
		inP = &in[0]
	}
	var got uintptr
	hr, _, _ := procExec.Call(uintptr(m.h), uintptr(unsafe.Pointer(n)), uintptr(unsafe.Pointer(inP)), uintptr(len(in)),
		uintptr(unsafe.Pointer(&out[0])), uintptr(outN), uintptr(unsafe.Pointer(&got)))
	if hr != 0 {
		return nil, fmt.Errorf("pawnio %s: %#x", name, uint32(hr))
	}
	return out[:min(int(got), outN)], nil
}

func (m *Module) Close() {
	if m.h != 0 {
		procClose.Call(uintptr(m.h))
		m.h = 0
	}
}
