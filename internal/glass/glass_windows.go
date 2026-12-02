// Package glass puts a rounded pane of frosted glass under a window's
// content, as Pane does: Windows.UI.Composition draws the blurred desktop
// behind the window (a host backdrop brush), a tint and a hairline edge,
// clipped to corners rounder than the 8 DIPs Windows 11 allows, on a
// target below what mygo draws in its child surface window. The window must be Transparent, so its
// content leaves the glass to show.
//
// Everything here runs on the thread of the windows: mygo's main thread.
package glass

import (
	"fmt"
	"math"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	combase                         = windows.NewLazySystemDLL("combase.dll")
	procRoActivateInstance          = combase.NewProc("RoActivateInstance")
	procWindowsCreateString         = combase.NewProc("WindowsCreateString")
	procWindowsDeleteString         = combase.NewProc("WindowsDeleteString")
	coremessaging                   = windows.NewLazySystemDLL("CoreMessaging.dll")
	procCreateDispatcherQueueCtrl   = coremessaging.NewProc("CreateDispatcherQueueController")
	dwmapi                          = windows.NewLazySystemDLL("dwmapi.dll")
	procDwmSetWindowAttribute       = dwmapi.NewProc("DwmSetWindowAttribute")
	user32                          = windows.NewLazySystemDLL("user32.dll")
	procGetClientRect               = user32.NewProc("GetClientRect")
	procGetDpiForWindow             = user32.NewProc("GetDpiForWindow")
	iidICompositor                  = windows.GUID{Data1: 0xb403ca50, Data2: 0x7f8c, Data3: 0x4e83, Data4: [8]byte{0x98, 0x5f, 0xcc, 0x45, 0x06, 0x00, 0x36, 0xd8}}
	iidICompositor3                 = windows.GUID{Data1: 0xc9dd8ef0, Data2: 0x6eb1, Data3: 0x4e3c, Data4: [8]byte{0xa6, 0x58, 0x67, 0x5d, 0x9c, 0x64, 0xd4, 0xab}}
	iidICompositor5                 = windows.GUID{Data1: 0x48ea31ad, Data2: 0x7fcd, Data3: 0x4076, Data4: [8]byte{0xa7, 0x9c, 0x90, 0xcc, 0x4b, 0x85, 0x2c, 0x9b}}
	iidICompositor6                 = windows.GUID{Data1: 0x7a38b2bd, Data2: 0xcec8, Data3: 0x4eeb, Data4: [8]byte{0x83, 0x0f, 0xd8, 0xd0, 0x7a, 0xed, 0xeb, 0xc3}}
	iidICompositorDesktopInterop    = windows.GUID{Data1: 0x29e691fa, Data2: 0x4567, Data3: 0x4dca, Data4: [8]byte{0xb3, 0x19, 0xd0, 0xf2, 0x07, 0xeb, 0x68, 0x07}}
	iidICompositionTarget           = windows.GUID{Data1: 0xa1bea8ba, Data2: 0xd726, Data3: 0x4663, Data4: [8]byte{0x81, 0x29, 0x6b, 0x5e, 0x79, 0x27, 0xff, 0xa6}}
	iidIVisual                      = windows.GUID{Data1: 0x117e202d, Data2: 0xa859, Data3: 0x4c89, Data4: [8]byte{0x87, 0x3b, 0xc2, 0xaa, 0x56, 0x67, 0x88, 0xe3}}
	iidIContainerVisual             = windows.GUID{Data1: 0x02f6bc74, Data2: 0xed20, Data3: 0x4773, Data4: [8]byte{0xaf, 0xe6, 0xd4, 0x9b, 0x4a, 0x93, 0xdb, 0x32}}
	iidISpriteVisual                = windows.GUID{Data1: 0x08e05581, Data2: 0x1ad1, Data3: 0x4f97, Data4: [8]byte{0x97, 0x57, 0x40, 0x2d, 0x76, 0xe4, 0x23, 0x3b}}
	iidICompositionBrush            = windows.GUID{Data1: 0xab0d7608, Data2: 0x30c0, Data3: 0x40e9, Data4: [8]byte{0xb5, 0x68, 0xb6, 0x0a, 0x6b, 0xd1, 0xfb, 0x46}}
	iidICompositionGeometry         = windows.GUID{Data1: 0xe985217c, Data2: 0x6a17, Data3: 0x4207, Data4: [8]byte{0xab, 0xd8, 0x5f, 0xd3, 0xdd, 0x61, 0x2a, 0x9d}}
	iidICompositionClip             = windows.GUID{Data1: 0x1ccd2a52, Data2: 0xcfc7, Data3: 0x4ace, Data4: [8]byte{0x99, 0x83, 0x14, 0x6b, 0xb8, 0xeb, 0x6a, 0x3c}}
	iidICompositionShape            = windows.GUID{Data1: 0xb47ce2f7, Data2: 0x9a88, Data3: 0x42c4, Data4: [8]byte{0x9e, 0x87, 0x2e, 0x50, 0x0c, 0xa8, 0x68, 0x8c}}
	iidICompositionSpriteShape      = windows.GUID{Data1: 0x401b61bb, Data2: 0x0007, Data3: 0x4363, Data4: [8]byte{0xb1, 0xf3, 0x6b, 0xcc, 0x00, 0x3f, 0xb8, 0x3e}}
	iidIShapeVisual                 = windows.GUID{Data1: 0xf2bd13c3, Data2: 0xba7e, Data3: 0x4b0f, Data4: [8]byte{0x91, 0x26, 0xff, 0xb7, 0x53, 0x6b, 0x81, 0x76}}
	iidICompositionColorBrush       = windows.GUID{Data1: 0x2b264c5e, Data2: 0xbf35, Data3: 0x4831, Data4: [8]byte{0x86, 0x42, 0xcf, 0x70, 0xc2, 0x0f, 0xff, 0x2f}}
	iidICompositionRoundedRectangle = windows.GUID{Data1: 0x8770c822, Data2: 0x1d50, Data3: 0x4b8b, Data4: [8]byte{0xb0, 0x13, 0x7c, 0x9a, 0x0e, 0x46, 0x93, 0x5f}}
)

// Vtable slots, from windows.ui.composition.h: IInspectable takes 0-5.
const (
	slotRelease = 2

	compositorCreateColorBrushWithColor = 8
	compositorCreateContainerVisual     = 9
	compositorCreateSpriteVisual        = 22
	compositor3CreateHostBackdropBrush  = 6
	compositor5CreateRoundedRectGeom    = 20
	compositor5CreateShapeVisual        = 21
	compositor5CreateSpriteShapeWithGeo = 23
	compositor6CreateGeometricClipWith  = 7
	desktopInteropCreateTarget          = 3 // IUnknown, then CreateDesktopWindowTarget
	targetPutRoot                       = 7
	visualPutCenterPoint                = 13
	visualPutClip                       = 15
	visualPutOpacity                    = 23
	visualPutScale                      = 34
	visualPutSize                       = 36
	containerGetChildren                = 6
	collectionInsertAtBottom            = 8
	collectionInsertAtTop               = 9
	spriteVisualPutBrush                = 7
	colorBrushPutColor                  = 7
	roundedPutCornerRadius              = 7
	roundedPutOffset                    = 9
	roundedPutSize                      = 11
	shapeVisualGetShapes                = 6
	vectorAppend                        = 13
	spriteShapePutFillBrush             = 7
	spriteShapePutStrokeBrush           = 13
	spriteShapePutStrokeThickness       = 28
	shapePutOffset                      = 9
)

type obj = unsafe.Pointer

func call(o obj, slot int, args ...uintptr) error {
	vtbl := *(*unsafe.Pointer)(o)
	fn := *(*uintptr)(unsafe.Add(vtbl, slot*int(unsafe.Sizeof(uintptr(0)))))
	hr, _, _ := syscall.SyscallN(fn, append([]uintptr{uintptr(o)}, args...)...)
	if int32(hr) < 0 {
		return fmt.Errorf("glass: slot %d: %#x", slot, uint32(hr))
	}
	return nil
}

func qi(o obj, iid *windows.GUID) (obj, error) {
	var out obj
	if err := call(o, 0, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&out))); err != nil {
		return nil, err
	}
	return out, nil
}

func release(o obj) {
	if o != nil {
		call(o, slotRelease)
	}
}

// out calls a factory method whose last argument receives an object.
func out(o obj, slot int, args ...uintptr) (obj, error) {
	var r obj
	if err := call(o, slot, append(args, uintptr(unsafe.Pointer(&r)))...); err != nil {
		return nil, err
	}
	return r, nil
}

// vec2 packs a Vector2, which the x64 ABI passes by value in a register.
func vec2(x, y float32) uintptr {
	return uintptr(math.Float32bits(x)) | uintptr(math.Float32bits(y))<<32
}

// color packs a Windows.UI.Color {A, R, G, B}.
func color(r, g, b uint8, a float64) uintptr {
	return uintptr(uint8(a*255+0.5)) | uintptr(r)<<8 | uintptr(g)<<16 | uintptr(b)<<24
}

var compositor struct {
	c, c3, c5, c6 obj
	err           error
	done          bool
}

func ensureCompositor() error {
	if compositor.done {
		return compositor.err
	}
	compositor.done = true
	// a dispatcher queue on this thread, which the compositor needs; the
	// thread's own message loop runs it
	opts := [3]uint32{12, 2 /* DQTYPE_THREAD_CURRENT */, 0 /* DQTAT_COM_NONE */}
	var ctrl obj
	r, _, _ := procCreateDispatcherQueueCtrl.Call(uintptr(unsafe.Pointer(&opts[0])), uintptr(unsafe.Pointer(&ctrl)))
	Debugf("dispatcher queue: %#x thread %d", uint32(r), windows.GetCurrentThreadId())
	name, _ := windows.UTF16FromString("Windows.UI.Composition.Compositor")
	var hs uintptr
	if r, _, _ := procWindowsCreateString.Call(uintptr(unsafe.Pointer(&name[0])), uintptr(len(name)-1), uintptr(unsafe.Pointer(&hs))); int32(r) < 0 {
		compositor.err = fmt.Errorf("glass: WindowsCreateString %#x", uint32(r))
		return compositor.err
	}
	defer procWindowsDeleteString.Call(hs)
	var insp obj
	if r, _, _ := procRoActivateInstance.Call(hs, uintptr(unsafe.Pointer(&insp))); int32(r) < 0 {
		compositor.err = fmt.Errorf("glass: no compositor: %#x", uint32(r))
		return compositor.err
	}
	c := &compositor
	for _, q := range []struct {
		dst *obj
		iid *windows.GUID
	}{{&c.c, &iidICompositor}, {&c.c3, &iidICompositor3}, {&c.c5, &iidICompositor5}, {&c.c6, &iidICompositor6}} {
		if *q.dst, c.err = qi(insp, q.iid); c.err != nil {
			return c.err
		}
	}
	release(insp)
	return nil
}

// Glass is the pane under one window.
type Glass struct {
	hwnd   uintptr
	radius float32 // DIPs
	dark   bool

	target, root   obj
	rootVisual     obj // IVisual of root: scale and opacity
	backdrop       obj // ISpriteVisual of the blurred desktop
	backdropVisual obj
	shapes         obj // IVisual of the tint and edge
	shadow         obj // IVisual of the shadow rings
	geom, clipGeom obj // ICompositionRoundedRectangleGeometry
	edgeGeom       obj
	edgeShape      obj // ICompositionShape, inset half a pixel
	tint, edge     obj // ICompositionColorBrush
	w, h, dpi      float32
	pad            [4]float32
	rings          []obj // ICompositionRoundedRectangleGeometry of the shadow
}

const shadowRings = 14

// Attach puts glass under hwnd's content. Call it on the window's thread.
//
// pad is the room around the pane, in DIPs (left, top, right, bottom),
// where its shadow falls.
func Attach(hwnd uintptr, radius float32, pad [4]float32, dark bool) (g *Glass, err error) {
	if err := ensureCompositor(); err != nil {
		return nil, err
	}
	c := &compositor
	g = &Glass{hwnd: hwnd, radius: radius, pad: pad, dark: dark}
	// Windows draws neither its corners nor its border; the glass shows
	// what is behind the window
	dwm := func(attr uint32, v int32) {
		procDwmSetWindowAttribute.Call(hwnd, uintptr(attr), uintptr(unsafe.Pointer(&v)), 4)
	}
	dwm(33, 1)  // DWMWA_WINDOW_CORNER_PREFERENCE: DWMWCP_DONOTROUND
	dwm(34, -2) // DWMWA_BORDER_COLOR: DWMWA_COLOR_NONE
	dwm(17, 1)  // DWMWA_USE_HOSTBACKDROPBRUSH
	interop, err := qi(c.c, &iidICompositorDesktopInterop)
	if err != nil {
		return nil, err
	}
	defer release(interop)
	// mygo draws native UI in a child window, through its own topmost
	// target: the glass goes on a target of that window, below it
	dwt, err := out(interop, desktopInteropCreateTarget, childSurface(hwnd), 0)
	if err != nil {
		return nil, err
	}
	defer release(dwt)
	if g.target, err = qi(dwt, &iidICompositionTarget); err != nil {
		return nil, err
	}

	// root container
	cv, err := out(c.c, compositorCreateContainerVisual)
	if err != nil {
		return nil, err
	}
	g.root = cv
	g.rootVisual, _ = qi(cv, &iidIVisual)
	if err := call(g.target, targetPutRoot, uintptr(g.rootVisual)); err != nil {
		return nil, err
	}
	children, err := out(cv, containerGetChildren)
	if err != nil {
		return nil, err
	}
	defer release(children)

	// the blurred desktop, clipped to the rounded rectangle
	sv, err := out(c.c, compositorCreateSpriteVisual)
	if err != nil {
		return nil, err
	}
	g.backdrop = sv
	hb, err := out(c.c3, compositor3CreateHostBackdropBrush)
	if err != nil {
		return nil, err
	}
	hbBrush, _ := qi(hb, &iidICompositionBrush)
	release(hb)
	if err := call(sv, spriteVisualPutBrush, uintptr(hbBrush)); err != nil {
		return nil, err
	}
	release(hbBrush)
	if g.clipGeom, err = out(c.c5, compositor5CreateRoundedRectGeom); err != nil {
		return nil, err
	}
	cg, _ := qi(g.clipGeom, &iidICompositionGeometry)
	clip, err := out(c.c6, compositor6CreateGeometricClipWith, uintptr(cg))
	release(cg)
	if err != nil {
		return nil, err
	}
	clipBase, _ := qi(clip, &iidICompositionClip)
	release(clip)
	g.backdropVisual, _ = qi(sv, &iidIVisual)
	if err := call(g.backdropVisual, visualPutClip, uintptr(clipBase)); err != nil {
		return nil, err
	}
	release(clipBase)
	if err := call(children, collectionInsertAtTop, uintptr(g.backdropVisual)); err != nil {
		return nil, err
	}

	// the tint and the edge: shapes, which draw their curves smooth
	shv, err := out(c.c5, compositor5CreateShapeVisual)
	if err != nil {
		return nil, err
	}
	g.shapes, _ = qi(shv, &iidIVisual)
	shapes, err := out(shv, shapeVisualGetShapes)
	release(shv)
	if err != nil {
		return nil, err
	}
	defer release(shapes)
	if g.geom, err = out(c.c5, compositor5CreateRoundedRectGeom); err != nil {
		return nil, err
	}
	if g.edgeGeom, err = out(c.c5, compositor5CreateRoundedRectGeom); err != nil {
		return nil, err
	}
	tintCB, err := out(c.c, compositorCreateColorBrushWithColor, 0)
	if err != nil {
		return nil, err
	}
	g.tint = tintCB
	edgeCB, err := out(c.c, compositorCreateColorBrushWithColor, 0)
	if err != nil {
		return nil, err
	}
	g.edge = edgeCB
	add := func(coll, geom, brush obj, stroke bool) (obj, error) {
		gg, _ := qi(geom, &iidICompositionGeometry)
		defer release(gg)
		ss, err := out(c.c5, compositor5CreateSpriteShapeWithGeo, uintptr(gg))
		if err != nil {
			return nil, err
		}
		defer release(ss)
		b, _ := qi(brush, &iidICompositionBrush)
		defer release(b)
		if stroke {
			if err := call(ss, spriteShapePutStrokeBrush, uintptr(b)); err != nil {
				return nil, err
			}
			if err := call(ss, spriteShapePutStrokeThickness, uintptr(math.Float32bits(1))); err != nil {
				return nil, err
			}
		} else if err := call(ss, spriteShapePutFillBrush, uintptr(b)); err != nil {
			return nil, err
		}
		shape, _ := qi(ss, &iidICompositionShape)
		if err := call(coll, vectorAppend, uintptr(shape)); err != nil {
			release(shape)
			return nil, err
		}
		return shape, nil
	}
	// the shadow: rings of faint black, wider and lower each, on a visual
	// under the opaque backdrop, so only what falls outside the pane shows
	shadowSV, err := out(c.c5, compositor5CreateShapeVisual)
	if err != nil {
		return nil, err
	}
	g.shadow, _ = qi(shadowSV, &iidIVisual)
	shadowShapes, err := out(shadowSV, shapeVisualGetShapes)
	release(shadowSV)
	if err != nil {
		return nil, err
	}
	defer release(shadowShapes)
	if err := call(children, collectionInsertAtBottom, uintptr(g.shadow)); err != nil {
		return nil, err
	}
	for i := range shadowRings {
		geom, err := out(c.c5, compositor5CreateRoundedRectGeom)
		if err != nil {
			return nil, err
		}
		a := 0.9 * math.Pow(1-float64(i)/shadowRings, 2) / shadowRings
		brush, err := out(c.c, compositorCreateColorBrushWithColor, color(0, 0, 0, a))
		if err != nil {
			return nil, err
		}
		ring, err := add(shadowShapes, geom, brush, false)
		release(brush)
		if err != nil {
			return nil, err
		}
		release(ring)
		g.rings = append(g.rings, geom)
	}
	fill, err := add(shapes, g.geom, g.tint, false)
	if err != nil {
		return nil, err
	}
	release(fill)
	if g.edgeShape, err = add(shapes, g.edgeGeom, g.edge, true); err != nil {
		return nil, err
	}
	if err := call(children, collectionInsertAtTop, uintptr(g.shapes)); err != nil {
		return nil, err
	}
	g.SetDark(dark)
	g.Sync()
	return g, nil
}

// transparency reports whether Windows' transparency effects are on;
// without them the backdrop shows nothing and the tint goes opaque.
func transparency() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE)
	if err != nil {
		return true
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue("EnableTransparency")
	return err != nil || v != 0
}

// SetDark tints the glass for the dark or the light theme.
func (g *Glass) SetDark(dark bool) {
	g.dark = dark
	a := 0.72
	if !transparency() {
		a = 1
	}
	if dark {
		call(g.tint, colorBrushPutColor, color(24, 26, 33, a))
		call(g.edge, colorBrushPutColor, color(255, 255, 255, 0.13))
	} else {
		call(g.tint, colorBrushPutColor, color(246, 247, 250, a))
		call(g.edge, colorBrushPutColor, color(0, 0, 0, 0.12))
	}
}

// Sync fits the glass to the window's client area and DPI, after a resize.
func (g *Glass) Sync() {
	var r [4]int32
	procGetClientRect.Call(g.hwnd, uintptr(unsafe.Pointer(&r[0])))
	dpi, _, _ := procGetDpiForWindow.Call(g.hwnd)
	w, h, s := float32(r[2]-r[0]), float32(r[3]-r[1]), float32(dpi)/96
	if s <= 0 {
		s = 1
	}
	if w == g.w && h == g.h && s == g.dpi {
		return
	}
	g.w, g.h, g.dpi = w, h, s
	Debugf("sync %v x %v @%v", w, h, s)
	rad := g.radius * s
	call(g.backdropVisual, visualPutSize, vec2(w, h))
	call(g.shapes, visualPutSize, vec2(w, h))
	call(g.shadow, visualPutSize, vec2(w, h))
	// the pane, inside the padding
	x, y := g.pad[0]*s, g.pad[1]*s
	pw, ph := w-x-g.pad[2]*s, h-y-g.pad[3]*s
	for _, geom := range []obj{g.clipGeom, g.geom} {
		call(geom, roundedPutOffset, vec2(x, y))
		call(geom, roundedPutSize, vec2(pw, ph))
		call(geom, roundedPutCornerRadius, vec2(rad, rad))
	}
	// the hairline sits half a pixel in, so all of it shows
	call(g.edgeGeom, roundedPutOffset, vec2(x+0.5, y+0.5))
	call(g.edgeGeom, roundedPutSize, vec2(pw-1, ph-1))
	call(g.edgeGeom, roundedPutCornerRadius, vec2(rad-0.5, rad-0.5))
	// each ring spreads further and falls lower, to 24 and 12 DIPs
	for i, geom := range g.rings {
		f := float32(i+1) / shadowRings
		e, dy := 24*f*s, 12*f*s
		call(geom, roundedPutOffset, vec2(x-e, y-e+dy))
		call(geom, roundedPutSize, vec2(pw+2*e, ph+2*e))
		call(geom, roundedPutCornerRadius, vec2(rad+e, rad+e))
	}
	center := [3]float32{x + pw/2, y + ph/2, 0}
	call(g.rootVisual, visualPutCenterPoint, uintptr(unsafe.Pointer(&center[0])))
}

// Set scales the glass about its center and fades it, for the window's
// entrance and exit.
func (g *Glass) Set(scale, opacity float32) {
	v := [3]float32{scale, scale, 1}
	call(g.rootVisual, visualPutScale, uintptr(unsafe.Pointer(&v[0])))
	call(g.rootVisual, visualPutOpacity, uintptr(math.Float32bits(opacity)))
}

// Debugf logs when set, for tracing.
var Debugf = func(string, ...any) {}

var procFindWindowExW = user32.NewProc("FindWindowExW")

// childSurface is the child window mygo draws native UI in.
func childSurface(hwnd uintptr) uintptr {
	cls, _ := windows.UTF16PtrFromString("MyGoSurface")
	h, _, _ := procFindWindowExW.Call(hwnd, 0, uintptr(unsafe.Pointer(cls)), 0)
	if h == 0 {
		return hwnd
	}
	return h
}
