package sys

import (
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// adlx reads AMD GPU temperature and board power through amdadlx64.dll,
// which the Adrenalin driver installs in System32. No elevation needed.
// The interfaces are C vtables; the slot numbers below follow the ADLX
// SDK headers (ISystem.h, IPerformanceMonitoring.h).
type adlx struct {
	perf, gpu unsafe.Pointer
}

const (
	adlxVersion = 2<<48 | 0<<32 | 0<<16 | 125 // ADLX_FULL_VERSION the slots are from

	sysGetGPUs                  = 1
	sysGetPerformanceMonitoring = 9
	listSize                    = 3
	listAtGPU                   = 11
	ifaceRelease                = 1
	gpuTotalVRAM                = 12
	perfGetCurrentGPUMetrics    = 18
	metricsGPUTemperature       = 7
	metricsGPUPower             = 9
	metricsGPUTotalBoardPower   = 10
)

// vcall calls slot i of obj's vtable with obj as this.
func vcall(obj unsafe.Pointer, i int, args ...uintptr) uintptr {
	vtbl := *(*unsafe.Pointer)(obj)
	fn := *(*uintptr)(unsafe.Add(vtbl, i*int(unsafe.Sizeof(uintptr(0)))))
	r, _, _ := syscall.SyscallN(fn, append([]uintptr{uintptr(obj)}, args...)...)
	return r
}

func openADLX() *adlx {
	dll := windows.NewLazySystemDLL("amdadlx64.dll")
	if dll.Load() != nil {
		return nil
	}
	var system unsafe.Pointer
	if r, _, _ := dll.NewProc("ADLXInitialize").Call(adlxVersion, uintptr(unsafe.Pointer(&system))); r != 0 || system == nil {
		return nil
	}
	a := &adlx{}
	if vcall(system, sysGetPerformanceMonitoring, uintptr(unsafe.Pointer(&a.perf))) != 0 || a.perf == nil {
		return nil
	}
	var list unsafe.Pointer
	if vcall(system, sysGetGPUs, uintptr(unsafe.Pointer(&list))) != 0 || list == nil {
		return nil
	}
	defer vcall(list, ifaceRelease)
	// the GPU with the most VRAM: the discrete card next to an iGPU
	var best uint32
	for i := range uint32(vcall(list, listSize)) {
		var g unsafe.Pointer
		if vcall(list, listAtGPU, uintptr(i), uintptr(unsafe.Pointer(&g))) != 0 || g == nil {
			continue
		}
		var mb uint32
		vcall(g, gpuTotalVRAM, uintptr(unsafe.Pointer(&mb)))
		if a.gpu == nil || mb > best {
			if a.gpu != nil {
				vcall(a.gpu, ifaceRelease)
			}
			a.gpu, best = g, mb
		} else {
			vcall(g, ifaceRelease)
		}
	}
	if a.gpu == nil {
		return nil
	}
	return a
}

func (a *adlx) sample() (tempC, watts float64) {
	var m unsafe.Pointer
	if vcall(a.perf, perfGetCurrentGPUMetrics, uintptr(a.gpu), uintptr(unsafe.Pointer(&m))) != 0 || m == nil {
		return
	}
	defer vcall(m, ifaceRelease)
	var v float64
	if vcall(m, metricsGPUTemperature, uintptr(unsafe.Pointer(&v))) == 0 {
		tempC = v
	}
	if vcall(m, metricsGPUTotalBoardPower, uintptr(unsafe.Pointer(&v))) == 0 && v > 0 {
		watts = v
	} else if vcall(m, metricsGPUPower, uintptr(unsafe.Pointer(&v))) == 0 {
		watts = v
	}
	return
}
