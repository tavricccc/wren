package popup

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	imm32                    = windows.NewLazySystemDLL("imm32.dll")
	procImmGetContext        = imm32.NewProc("ImmGetContext")
	procImmReleaseContext    = imm32.NewProc("ImmReleaseContext")
	procImmGetCompositionStr = imm32.NewProc("ImmGetCompositionStringW")
	procGetFocus             = windows.NewLazySystemDLL("user32.dll").NewProc("GetFocus")
)

const gcsCompStr = 0x0008

// imeComposition returns what the input method composes in the window with
// the keyboard focus on this thread, not yet committed. The UI toolkit keeps
// it out of the bound value and exposes only whether one is active.
func imeComposition() string {
	hwnd, _, _ := procGetFocus.Call()
	if hwnd == 0 {
		return ""
	}
	himc, _, _ := procImmGetContext.Call(hwnd)
	if himc == 0 {
		return ""
	}
	defer procImmReleaseContext.Call(hwnd, himc)
	n, _, _ := procImmGetCompositionStr.Call(himc, gcsCompStr, 0, 0)
	if int32(n) <= 0 {
		return ""
	}
	buf := make([]uint16, n/2)
	procImmGetCompositionStr.Call(himc, gcsCompStr, uintptr(unsafe.Pointer(&buf[0])), n)
	return windows.UTF16ToString(buf)
}
