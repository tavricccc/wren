//go:build windows

package popup

import (
	"image"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"github.com/egoist/mygo/ui"
	"golang.org/x/sys/windows"
)

var (
	iconOle32                       = windows.NewLazySystemDLL("ole32.dll")
	iconShell32                     = windows.NewLazySystemDLL("shell32.dll")
	iconGdi32                       = windows.NewLazySystemDLL("gdi32.dll")
	procCoInitializeEx              = iconOle32.NewProc("CoInitializeEx")
	procSHCreateItemFromParsingName = iconShell32.NewProc("SHCreateItemFromParsingName")
	procGetObjectW                  = iconGdi32.NewProc("GetObjectW")
	procDeleteObject                = iconGdi32.NewProc("DeleteObject")

	iidIShellItemImageFactory = windows.GUID{
		Data1: 0xbcc18b79,
		Data2: 0xba16,
		Data3: 0x442f,
		Data4: [8]byte{0x80, 0xc4, 0x8a, 0x59, 0xc3, 0x0c, 0x46, 0x3b},
	}
)

const (
	coinitApartmentThreaded = 0x2
	siigbfIconOnly          = 0x4
	iconWorkerCount         = 4
)

type dibSection struct {
	bmType, bmWidth, bmHeight, bmWidthBytes int32
	bmPlanes, bmBitsPixel                   uint16
	bmBits                                  unsafe.Pointer
	biSize                                  uint32
	biWidth, biHeight                       int32
	rest                                    [7]uint32
	_                                       [3]uint32
	_                                       uintptr
	_                                       uint32
}

type iconJob struct {
	path string
	px   int
	res  chan *image.NRGBA
}

var (
	iconPoolOnce sync.Once
	iconPoolCh   chan iconJob
)

func startIconPool() {
	iconPoolOnce.Do(func() {
		iconPoolCh = make(chan iconJob, 256)
		for range iconWorkerCount {
			go iconWorker(iconPoolCh)
		}
	})
}

func iconWorker(jobs <-chan iconJob) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	_, _, _ = procCoInitializeEx.Call(0, coinitApartmentThreaded)
	for j := range jobs {
		j.res <- loadFileIconSTA(j.path, j.px)
	}
}

// LoadFileIcon extracts the shell icon for path at px×px pixels on a background
// STA worker thread, converting the DIB directly into a ui.Bitmap without
// touching the UI main thread or encoding/decoding PNG.
func LoadFileIcon(path string, px int) *ui.Bitmap {
	if path == "" || px <= 0 {
		return nil
	}
	return LoadFileIcons([]string{path}, px)[path]
}

// LoadFileIcons extracts shell icons for all unique non-empty paths in parallel
// across the background STA worker pool.
func LoadFileIcons(paths []string, px int) map[string]*ui.Bitmap {
	return iconBitmaps(paths, loadFileImages(paths, px))
}

func loadFileImages(paths []string, px int) map[string]*image.NRGBA {
	out := make(map[string]*image.NRGBA, len(paths))
	if len(paths) == 0 || px <= 0 {
		return out
	}
	startIconPool()
	type pending struct {
		path string
		res  chan *image.NRGBA
	}
	seen := make(map[string]bool, len(paths))
	jobs := make([]pending, 0, len(paths))
	for _, p := range paths {
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		res := make(chan *image.NRGBA, 1)
		jobs = append(jobs, pending{path: p, res: res})
		go func(path string, ch chan *image.NRGBA) {
			iconPoolCh <- iconJob{path: path, px: px, res: ch}
		}(p, res)
	}
	for _, j := range jobs {
		out[j.path] = <-j.res
	}
	return out
}

func loadFileIconSTA(path string, px int) *image.NRGBA {
	u16, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil
	}
	var factory unsafe.Pointer
	hr, _, _ := procSHCreateItemFromParsingName.Call(
		uintptr(unsafe.Pointer(u16)),
		0,
		uintptr(unsafe.Pointer(&iidIShellItemImageFactory)),
		uintptr(unsafe.Pointer(&factory)),
	)
	if int32(hr) < 0 || factory == nil {
		return nil
	}
	defer comRelease(factory)

	var hbm uintptr
	sz := uintptr(uint32(px)) | uintptr(uint32(px))<<32
	hr = comCall(factory, 3, sz, siigbfIconOnly, uintptr(unsafe.Pointer(&hbm)))
	if int32(hr) < 0 || hbm == 0 {
		return nil
	}
	defer procDeleteObject.Call(hbm)

	return dibToNRGBA(hbm)
}

func comCall(obj unsafe.Pointer, slot int, args ...uintptr) uintptr {
	vtbl := *(*unsafe.Pointer)(obj)
	fn := *(*uintptr)(unsafe.Add(vtbl, slot*int(unsafe.Sizeof(uintptr(0)))))
	r, _, _ := syscall.SyscallN(fn, append([]uintptr{uintptr(obj)}, args...)...)
	return r
}

func comRelease(obj unsafe.Pointer) {
	if obj != nil {
		comCall(obj, 2)
	}
}

func dibToNRGBA(hbm uintptr) *image.NRGBA {
	var ds dibSection
	r, _, _ := procGetObjectW.Call(hbm, unsafe.Sizeof(ds), uintptr(unsafe.Pointer(&ds)))
	if r == 0 || ds.bmBits == nil || ds.bmBitsPixel != 32 {
		return nil
	}
	w, h := int(ds.bmWidth), int(ds.bmHeight)
	stride := int(ds.bmWidthBytes)
	if w <= 0 || h <= 0 || stride < w*4 {
		return nil
	}
	src := unsafe.Slice((*byte)(ds.bmBits), stride*h)
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		row := y
		if ds.biHeight > 0 { // bottom-up DIB
			row = h - 1 - y
		}
		s := src[row*stride:]
		d := img.Pix[y*img.Stride:]
		for x := range w {
			d[4*x], d[4*x+1], d[4*x+2], d[4*x+3] = s[4*x+2], s[4*x+1], s[4*x], s[4*x+3]
		}
	}
	return img
}
