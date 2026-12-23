// Wren is a Windows 11 launcher and system monitor that lives in the
// notification area.
package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"log"
	"os"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"wingo/internal/launcher"
	"wingo/internal/monitor"
	"wingo/internal/popup"
	"wingo/internal/settings"
	"wingo/internal/update"
	"wingo/internal/usage"
	"wingo/internal/winkey"
)

type app struct {
	tray  *mygo.Tray
	panel *mygo.Window // the popup, hidden while closed
	pop   *popup.Popup
	data  *monitor.Data

	usageSvc  *usage.Service
	usageSnap *usage.Snapshot
	updates   *update.Service

	quitting   bool
	dialogOpen bool
	prefs      settings.Settings

	lwin      *mygo.Window // the launcher, hidden while closed
	lau       *popup.Launcher
	trayWin   *mygo.Window // the custom tray right-click menu
	trayMenu  *popup.TrayMenu
	index     *launcher.Index
	usage     *launcher.Usage
	indexedAt time.Time
	pmo, lmo  *motion     // the popup's and the launcher's comings and goings
	tmo       *motion     // the tray menu's comings and goings
	lguard    *focusGuard // watches the open launcher, see guardFocus
	warm      warmupState
	trim      *time.Timer // gives unused memory back, see trimSoon
}

func (a *app) showPopup() {
	a.tmo.hide()
	a.lmo.hide()
	a.panel.Update(func() {
		a.pop.Reset()
		a.pop.SetExpanded(false, true)
		a.pop.Data = a.data
		a.pop.Usage = a.usageSnap
	})
	if !a.panel.IsVisible() {
		a.place()
	}
	a.pmo.show()
}

func (a *app) togglePopup() {
	a.pmo.toggle(a.showPopup)
}

// place puts the popup above the tray icon, inside the work area of its
// display; an icon in the overflow area has no bounds, so the popup goes
// to the work area's bottom-right corner.
func (a *app) place() {
	const gap = 8
	anchor := a.tray.Bounds()
	pt := mygo.Screen.CursorScreenPoint()
	if anchor.Width > 0 && anchor.Height > 0 {
		pt = mygo.Point{X: anchor.X + anchor.Width/2, Y: anchor.Y + anchor.Height/2}
	}
	area := mygo.Screen.DisplayNearestPoint(pt).WorkArea
	b := a.panel.Bounds()
	// place the panel; the window has the shadow's room around it
	b.Width, b.Height = popup.Width, popup.Height
	x := area.X + area.Width - b.Width - gap
	y := area.Y + area.Height - b.Height - gap
	slideDY := 14.0
	if anchor.Width > 0 && anchor.Height > 0 {
		x = anchor.X + (anchor.Width-b.Width)/2
		if anchor.Y > area.Y+area.Height/2 {
			y = anchor.Y - b.Height - gap
			slideDY = 14
		} else {
			y = anchor.Y + anchor.Height + gap
			slideDY = -14
		}
	}
	x = max(area.X+gap, min(x, area.X+area.Width-b.Width-gap))
	y = max(area.Y+gap, min(y, area.Y+area.Height-b.Height-gap))
	if os.Getenv("WINGO_DEBUG") != "" {
		log.Printf("place anchor=%+v area=%+v bounds=%+v -> %d,%d", anchor, area, b, x, y)
	}
	// The window has room for the expanded panel, which grows from the
	// collapsed one away from the tray: up and left, or down and left.
	fx := x + b.Width - popup.FullWidth
	fy := y
	if slideDY > 0 {
		fy = y + b.Height - popup.FullHeight
	}
	fx = max(area.X+gap, min(fx, area.X+area.Width-popup.FullWidth-gap))
	fy = max(area.Y+gap, min(fy, area.Y+area.Height-popup.FullHeight-gap))
	cx, cy := x-fx, y-fy
	a.panel.Update(func() { a.pop.CompactAt = ui.Point{X: float32(cx), Y: float32(cy)} })
	a.pmo.setAnchor(fx, fy, slideDY)
	a.panel.SetPosition(fx-int(popup.PopupShell.Pad[0]), fy-int(popup.PopupShell.Pad[1]))
	if os.Getenv("WINGO_DEBUG") != "" {
		d := mygo.Screen.DisplayNearestPoint(pt)
		log.Printf("display %+v after=%+v", d, a.panel.Bounds())
	}
}

func (a *app) placeTrayMenu() {
	const gap = 8
	pt := mygo.Screen.CursorScreenPoint()
	anchor := a.tray.Bounds()
	area := mygo.Screen.DisplayNearestPoint(pt).WorkArea
	w, h := popup.TrayMenuWidth, a.trayMenu.Height()
	x := pt.X - w/2
	y := pt.Y - h - gap
	slideDY := 12.0
	if anchor.Width > 0 && anchor.Height > 0 {
		if anchor.Y > area.Y+area.Height/2 {
			y = anchor.Y - h - gap
			slideDY = 12
		} else {
			y = anchor.Y + anchor.Height + gap
			slideDY = -12
		}
	} else if y < area.Y+gap {
		y = pt.Y + gap
		slideDY = -12
	}
	x = max(area.X+gap, min(x, area.X+area.Width-w-gap))
	y = max(area.Y+gap, min(y, area.Y+area.Height-h-gap))
	a.tmo.setAnchor(x, y, slideDY)
	a.trayWin.SetPosition(x-int(popup.TrayMenuShell.Pad[0]), y-int(popup.TrayMenuShell.Pad[1]))
}

func (a *app) showTrayMenu() {
	a.pmo.hide()
	a.lmo.hide()
	a.trayWin.Update(func() {
		a.trayMenu.Reset()
		a.trayMenu.Accent = a.pop.Accent
	})
	a.tmo.resize(a.trayMenu.Height()) // hidden, so at once
	a.placeTrayMenu()
	a.tmo.show()
}

func (a *app) makePanel() {
	a.pop.Host = a.makeSettingsHost()
	a.pop.Dash = popup.NewDashboard()
	a.pop.Dash.SetRange(a.prefs.DashRange)
	a.pop.Dash.OnRangeChange = func(rng int) {
		a.prefs.DashRange = rng
		a.savePrefs()
	}
	a.pop.Dash.OnRefresh = func() {
		if a.usageSvc != nil {
			a.usageSvc.RefreshNow()
		}
	}
	// Only the panel takes the mouse; around it, clicks reach what is behind.
	a.pop.OnPanel = func(r ui.Rect) {
		sh := popup.PopupShell
		a.panel.SetInputRegion([]mygo.Rectangle{{
			X: int(sh.Pad[0] + r.X), Y: int(sh.Pad[1] + r.Y), Width: int(r.W + 0.5), Height: int(r.H + 0.5),
		}})
	}
	a.pop.OnView = a.syncUsageShown
	a.pop.OnUsageRefresh = func() {
		if a.usageSvc != nil {
			a.usageSvc.RefreshNow()
		}
	}
	a.panel = mygo.NewWindow(mygo.WindowOptions{
		Title:         "Wren",
		Panel:         true,
		Hidden:        true,
		Frameless:     true,
		Transparent:   true,
		DisableShadow: true, // the panel draws its own, round as its corners
		Width:         popup.FullWidth + popup.PopupShell.PadX(),
		Height:        popup.FullHeight + popup.PopupShell.PadY(),
		DisableResize: true,
		Content:       ui.View(a.pop.View),
	})
	a.pop.Close = func() { a.pmo.hide() }
	a.pop.Post = func(fn func()) { mygo.RunOnMain(func() { a.panel.Update(fn) }) }
	a.panel.OnClose(func(e *mygo.CloseEvent) {
		if !a.quitting {
			e.PreventDefault()
			a.pmo.hide()
		}
	})
	a.panel.OnBlur(func() {
		if !a.dialogOpen {
			a.pmo.hide()
		}
	})
}

func (a *app) makeTrayMenu() {
	a.trayMenu = popup.NewTrayMenu()
	a.trayMenu.Accent = a.pop.Accent
	a.trayMenu.Close = func() { a.tmo.hide() }
	a.trayMenu.OnMonitor = func() { a.showPopup() }
	a.trayMenu.OnUsage = func() { a.showUsage() }
	a.trayMenu.OnLauncher = func() { a.showLauncher("") }
	a.trayMenu.OnSettings = func() { a.showSettings() }
	a.trayMenu.OnQuit = func() { mygo.App.Quit() }
	a.trayMenu.NoLauncher = func() bool { return a.prefs.NoLauncher }
	a.trayMenu.HotkeyHint = func() string {
		if !a.prefs.NoHotkey && a.prefs.Hotkey != "" {
			return strings.ReplaceAll(a.prefs.Hotkey, "+", " + ")
		}
		if !a.prefs.NoWinKey {
			return "Win"
		}
		return ""
	}
	a.trayWin = mygo.NewWindow(mygo.WindowOptions{
		Title:         "Wren menu",
		Panel:         true,
		Hidden:        true,
		Frameless:     true,
		Transparent:   true,
		DisableShadow: true,
		Width:         popup.TrayMenuWidth + popup.TrayMenuShell.PadX(),
		Height:        popup.TrayMenuMaxHeight + popup.TrayMenuShell.PadY(),
		DisableResize: true,
		Content:       ui.View(a.trayMenu.View),
	})
	a.trayWin.OnClose(func(e *mygo.CloseEvent) {
		if !a.quitting {
			e.PreventDefault()
			a.tmo.hide()
		}
	})
	a.trayWin.OnBlur(func() { a.tmo.hide() })
}

func (a *app) ready() {
	a.firstLogin()
	var err error
	a.tray, err = mygo.NewTray(mygo.TrayOptions{Icon: trayIcon(), ToolTip: "Wren"})
	if err != nil {
		log.Fatal("tray: ", err)
	}
	a.makePanel()
	a.makeTrayMenu()
	a.pmo = newMotion(a.panel, &a.pop.Look, popup.PopupShell, popup.FullWidth)
	a.tmo = newMotion(a.trayWin, &a.trayMenu.Look, popup.TrayMenuShell, popup.TrayMenuWidth)
	a.pmo.onHidden, a.tmo.onHidden = a.trimSoon, a.trimSoon

	// Start Syrtis usage engine background service (env vars applied before first FFI call).
	a.usageSvc = usage.NewService(a.dataConfig(), func(snap *usage.Snapshot) {
		mygo.RunOnMain(func() {
			a.usageSnap = snap
			if a.pmo.visible() {
				a.panel.Update(func() { a.pop.Usage = snap })
			}
		})
	})
	a.usageSnap = a.usageSvc.Snapshot()
	a.pop.Usage = a.usageSnap
	a.pmo.onShow, a.pmo.onHide = a.syncUsageShown, a.syncUsageShown
	a.usageSvc.Start()
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) { a.usageSvc.Stop() })

	a.setLauncher()
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) { winkey.Stop() })
	a.tray.OnClick(a.togglePopup)
	a.tray.OnRightClick(func() {
		a.tmo.toggle(a.showTrayMenu)
	})
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) { a.tray.Destroy() })
	a.startWarmup()
	a.startUpdates()
	a.maybeShot()

	stop := make(chan struct{})
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) { close(stop) })
	go monitor.Run(time.Second, stop, func(d *monitor.Data) {
		mygo.RunOnMain(func() {
			a.data = d
			if a.pmo.visible() {
				a.panel.Update(func() { a.pop.Data = d })
			}
			if a.lmo.visible() {
				a.lwin.Invalidate()
			}
		})
		a.warmMonitor(d)
	})
}

// setWinKey hooks or unhooks the Win key as the settings say.
func (a *app) setWinKey() {
	winkey.Stop()
	if a.prefs.NoLauncher || a.prefs.NoWinKey {
		return
	}
	// the hook thread must not wait on the main thread
	if err := winkey.Start(func() { go mygo.RunOnMain(a.toggleLauncher) }); err != nil {
		log.Print("win key: ", err)
	}
}

// trayIcon: four rounded tiles, a bento.
func trayIcon() []byte {
	img := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	ink := color.NRGBA{R: 143, G: 180, B: 255, A: 255}
	tiles := []image.Rectangle{image.Rect(3, 3, 15, 15), image.Rect(17, 3, 29, 13), image.Rect(3, 17, 15, 29), image.Rect(17, 15, 29, 29)}
	for _, r := range tiles {
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				// round the corners by 2px
				cx := min(x-r.Min.X, r.Max.X-1-x)
				cy := min(y-r.Min.Y, r.Max.Y-1-y)
				if cx+cy < 2 {
					continue
				}
				img.Set(x, y, ink)
			}
		}
	}
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	return b.Bytes()
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == popup.IconHelperArg {
		if err := popup.ServeIcons(os.Stdin, os.Stdout); err != nil {
			log.Fatal("icon helper: ", err)
		}
		return
	}
	if os.Getenv("WINGO_SHOT") == "" && !mygo.App.RequestSingleInstanceLock() {
		return
	}
	settings.Migrate()
	a := &app{pop: popup.New(), prefs: settings.Load()}
	a.pop.Accent = a.prefs.Accent
	popup.SetFont(a.prefs.Font)
	popup.SetMonoFont(a.prefs.MonoFont)
	popup.NetBits = a.prefs.NetBits
	if a.prefs.NoHotkey && a.prefs.NoWinKey {
		a.prefs.NoWinKey = false // keep a way to open the launcher
	}
	theme := a.prefs.Theme
	if v := os.Getenv("WINGO_THEME"); v != "" {
		theme = v
	}
	mygo.Theme.SetSource(mygo.ThemeSource(theme))
	if v := os.Getenv("WINGO_ACCENT"); v != "" {
		a.pop.Accent = v
	}
	mygo.App.SetName("Wren")
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) { a.quitting = true })
	mygo.App.OnQuitCanceled(func() { a.quitting = false })
	mygo.App.OnSecondInstance(func([]string, string) { a.togglePopup() })
	mygo.App.WhenReady(a.ready)
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
