package winkey

import (
	"errors"
	"runtime"
	"sync/atomic"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32                  = windows.NewLazySystemDLL("user32.dll")
	procSetWindowsHookExW   = user32.NewProc("SetWindowsHookExW")
	procUnhookWindowsHookEx = user32.NewProc("UnhookWindowsHookEx")
	procCallNextHookEx      = user32.NewProc("CallNextHookEx")
	procGetMessageW         = user32.NewProc("GetMessageW")
	procPostThreadMessageW  = user32.NewProc("PostThreadMessageW")
	procSendInput           = user32.NewProc("SendInput")
	procGetAsyncKeyState    = user32.NewProc("GetAsyncKeyState")
)

const (
	whKeyboardLL = 13
	whMouseLL    = 14
	wmKeyDown    = 0x0100
	wmKeyUp      = 0x0101
	wmSysKeyDown = 0x0104
	wmSysKeyUp   = 0x0105
	wmQuit       = 0x0012

	// inputTag marks the keys wingo sends, so the hook ignores them.
	inputTag = 0x57494E47 // "WING"
	// vkUnassigned has no meaning: a press of it between Win's press and
	// release makes Windows take Win as a combination and open no Start.
	vkUnassigned = 0xE8
)

type kbdllhookstruct struct {
	vkCode, scanCode, flags, time uint32
	extraInfo                     uintptr
}

type msllhookstruct struct {
	x, y                   int32
	mouseData, flags, time uint32
	extraInfo              uintptr
}

var (
	running  atomic.Bool
	threadID atomic.Uint32
	onTap    func()
	recog    tap
	mice     atomic.Uint64 // mouse button presses so far
	done     chan struct{} // closed as the hook thread ends

	keyboardProc = syscall.NewCallback(keyboard)
	mouseProc    = syscall.NewCallback(mouse)
)

// Start installs the hook on a thread of its own and calls fn, on that
// thread, after each lone Win press; fn must not block.
func Start(fn func()) error {
	if !running.CompareAndSwap(false, true) {
		return errors.New("winkey: already started")
	}
	onTap, recog = fn, tap{}
	errc := make(chan error, 1)
	end := make(chan struct{})
	done = end
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		defer close(end)
		defer running.Store(false)
		threadID.Store(windows.GetCurrentThreadId())
		var mod windows.Handle
		_ = windows.GetModuleHandleEx(0, nil, &mod)
		kb, _, err := procSetWindowsHookExW.Call(whKeyboardLL, keyboardProc, uintptr(mod), 0)
		if kb == 0 {
			errc <- err
			return
		}
		defer procUnhookWindowsHookEx.Call(kb)
		// without the mouse hook Win+click counts as a tap; that is all
		if ms, _, _ := procSetWindowsHookExW.Call(whMouseLL, mouseProc, uintptr(mod), 0); ms != 0 {
			defer procUnhookWindowsHookEx.Call(ms)
		}
		errc <- nil
		var msg [48]byte // MSG
		for {
			r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg[0])), 0, 0, 0)
			if r == 0 || int32(r) == -1 {
				return
			}
		}
	}()
	return <-errc
}

// Stop removes the hook and waits for its thread to end.
func Stop() {
	if !running.Load() {
		return
	}
	procPostThreadMessageW.Call(uintptr(threadID.Load()), wmQuit, 0, 0)
	<-done
}

func pressed(vk int) bool {
	r, _, _ := procGetAsyncKeyState.Call(uintptr(vk))
	return r&0x8000 != 0
}

func keyboard(code int32, kind uintptr, ev *kbdllhookstruct) uintptr {
	if code >= 0 {
		down := kind == wmKeyDown || kind == wmSysKeyDown
		up := kind == wmKeyUp || kind == wmSysKeyUp
		if down || up {
			own := ev.extraInfo == inputTag
			mods := pressed(0x11) || pressed(0x12) || pressed(0x10) // Ctrl, Alt, Shift
			if recog.feed(ev.vkCode, down, own, mice.Load(), mods) {
				releaseQuietly(uint16(ev.vkCode))
				if onTap != nil {
					onTap()
				}
				return 1 // the release went out already, after the blank key
			}
		}
	}
	r, _, _ := procCallNextHookEx.Call(0, uintptr(code), kind, uintptr(unsafe.Pointer(ev)))
	return r
}

func mouse(code int32, kind uintptr, ev *msllhookstruct) uintptr {
	if code >= 0 && ev.extraInfo != inputTag {
		switch kind {
		case 0x0201, 0x0204, 0x0207, 0x020B: // L, R, M, X button down
			mice.Add(1)
		}
	}
	r, _, _ := procCallNextHookEx.Call(0, uintptr(code), kind, uintptr(unsafe.Pointer(ev)))
	return r
}

// keyInput is an INPUT of type INPUT_KEYBOARD (40 bytes on amd64).
type keyInput struct {
	typ       uint32
	_         uint32
	vk, scan  uint16
	flags     uint32
	time      uint32
	_         uint32
	extraInfo uintptr
	_         [8]byte
}

func key(vk uint16, up bool) keyInput {
	k := keyInput{typ: 1, vk: vk, extraInfo: inputTag}
	if up {
		k.flags |= 0x0002 // KEYEVENTF_KEYUP
	}
	if vk == vkLWin || vk == vkRWin {
		k.flags |= 0x0001 // KEYEVENTF_EXTENDEDKEY
	}
	return k
}

// releaseQuietly sends a blank key's press and release, then the Win
// key's release: Windows sees Win+blank and opens no Start menu.
func releaseQuietly(win uint16) {
	in := [3]keyInput{key(vkUnassigned, false), key(vkUnassigned, true), key(win, true)}
	procSendInput.Call(3, uintptr(unsafe.Pointer(&in[0])), unsafe.Sizeof(in[0]))
}
