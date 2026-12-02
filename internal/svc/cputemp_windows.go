package svc

import (
	_ "embed"
	"errors"
	"runtime"
	"sync"
	"time"

	"golang.org/x/sys/windows"

	"wingo/internal/pawnio"
)

// Signed PawnIO modules (LGPL-2.1, third_party/pawnio/COPYING), release 0.2.12.
var (
	//go:embed modules/AMDFamily17.bin
	amdModule []byte
	//go:embed modules/IntelMSR.bin
	intelModule []byte
)

// cpuTemp reads the package temperature of an AMD Zen or Intel Core CPU.
type cpuTemp struct {
	mu    sync.Mutex
	mod   *pawnio.Module
	amd   bool
	tjMax float64
	pci   windows.Handle // the PCI config mutex other monitors share
}

func openCPUTemp() (*cpuTemp, error) {
	// a module's main() refuses the wrong vendor, so try both
	if m, err := pawnio.Load(amdModule); err == nil {
		name, _ := windows.UTF16PtrFromString(`Global\Access_PCI`)
		mu, err := windows.CreateMutex(nil, false, name)
		if err != nil && !errors.Is(err, windows.ERROR_ALREADY_EXISTS) { // another monitor made it
			m.Close()
			return nil, err
		}
		return &cpuTemp{mod: m, amd: true, pci: mu}, nil
	}
	m, err := pawnio.Load(intelModule)
	if err != nil {
		return nil, err
	}
	t := &cpuTemp{mod: m}
	v, err := m.Exec("ioctl_read_msr", []uint64{0x1A2}, 1) // MSR_TEMPERATURE_TARGET
	if err != nil {
		m.Close()
		return nil, err
	}
	t.tjMax = float64(v[0] >> 16 & 0xFF)
	if t.tjMax == 0 {
		t.tjMax = 100
	}
	return t, nil
}

// read returns °C.
func (t *cpuTemp) read() (float64, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.amd {
		v, err := t.mod.Exec("ioctl_read_msr", []uint64{0x1B1}, 1) // IA32_PACKAGE_THERM_STATUS
		if err != nil {
			return 0, err
		}
		if v[0]&(1<<31) == 0 {
			return 0, errors.New("package temperature not valid")
		}
		return t.tjMax - float64(v[0]>>16&0x7F), nil
	}
	// a mutex belongs to the thread that took it: release on the same one
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if ev, _ := windows.WaitForSingleObject(t.pci, 50); ev != windows.WAIT_OBJECT_0 && ev != windows.WAIT_ABANDONED {
		return 0, errors.New("PCI mutex busy")
	}
	v, err := t.mod.Exec("ioctl_read_smn", []uint64{0x00059800}, 1) // THM_TCON_CUR_TMP
	windows.ReleaseMutex(t.pci)
	if err != nil {
		return 0, err
	}
	c := float64(v[0]>>21&0x7FF) / 8
	if v[0]&0x80000 != 0 { // range select: reading is offset by 49°
		c -= 49
	}
	return c, nil
}

// Sensors samples on demand, at most twice a second.
type Sensors struct {
	mu   sync.Mutex
	cpu  *cpuTemp
	err  error
	net  *netTrace
	last Reading
	at   time.Time
}

func NewSensors() *Sensors {
	s := &Sensors{}
	s.cpu, s.err = openCPUTemp()
	s.net, _ = startNetTrace() // without it the UI shows no per-process net
	return s
}

func (s *Sensors) Read() Reading {
	s.mu.Lock()
	defer s.mu.Unlock()
	if time.Since(s.at) < 500*time.Millisecond {
		return s.last
	}
	r := Reading{}
	if s.cpu != nil {
		if c, err := s.cpu.read(); err == nil {
			r.CPUTemp = c
		} else {
			r.Err = err.Error()
		}
	} else if s.err != nil {
		r.Err = s.err.Error()
	}
	if s.net != nil {
		r.Net = s.net.totals()
	}
	s.last, s.at = r, time.Now()
	return r
}
