package sys

import (
	"golang.org/x/sys/windows"
)

// nvml reads NVIDIA GPU temperature and power through nvml.dll, which the
// driver installs in System32. No elevation needed.
type nvml struct {
	dev        uintptr
	temp, powr *windows.LazyProc
}

func openNVML() *nvml {
	dll := windows.NewLazySystemDLL("nvml.dll")
	if dll.Load() != nil {
		return nil
	}
	if r, _, _ := dll.NewProc("nvmlInit_v2").Call(); r != 0 {
		return nil
	}
	n := &nvml{temp: dll.NewProc("nvmlDeviceGetTemperature"), powr: dll.NewProc("nvmlDeviceGetPowerUsage")}
	if r, _, _ := dll.NewProc("nvmlDeviceGetHandleByIndex_v2").Call(0, uintptrOf(&n.dev)); r != 0 {
		return nil
	}
	return n
}

func (n *nvml) sample() (tempC, watts float64) {
	var t, mw uint32
	if r, _, _ := n.temp.Call(n.dev, 0 /* NVML_TEMPERATURE_GPU */, uintptrOf32(&t)); r == 0 {
		tempC = float64(t)
	}
	if r, _, _ := n.powr.Call(n.dev, uintptrOf32(&mw)); r == 0 {
		watts = float64(mw) / 1000
	}
	return
}
