// Wingo is a Windows 11 launcher and system monitor that lives in the
// notification area.
package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"log"
	"os"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"wingo/internal/glass"
	"wingo/internal/launcher"
	"wingo/internal/monitor"
	"wingo/internal/popup"
	"wingo/internal/settings"
	"wingo/internal/winkey"
)

type app struct {
	tray  *mygo.Tray
	panel *mygo.Window // the popup, hidden while closed
	pop   *popup.Popup
	data  *monitor.Data

	quitting bool
	prefs    settings.Settings

	glass     *glass.Glass // under the popup, or nil
	lglass    *glass.Glass // under the launcher, or nil
	lwin      *mygo.Window // the launcher, hidden while closed
	lau       *popup.Launcher
	index     *launcher.Index
	usage     *launcher.Usage
	indexedAt time.Time
	pmo, lmo  *motion // the popup's and the launcher's comings and goings
}

func (a *app) togglePopup() {
	a.pmo.toggle(func() {
		a.lmo.hide()
		a.pop.Reset()
		a.pop.Data = a.data
		if !a.panel.IsVisible() {
			a.place()
		}
		a.pmo.show()
	})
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
	if anchor.Width > 0 && anchor.Height > 0 {
		x = anchor.X + (anchor.Width-b.Width)/2
		if anchor.Y > area.Y+area.Height/2 {
			y = anchor.Y - b.Height - gap
		} else {
			y = anchor.Y + anchor.Height + gap
		}
	}
	x = max(area.X+gap, min(x, area.X+area.Width-b.Width-gap))
	y = max(area.Y+gap, min(y, area.Y+area.Height-b.Height-gap))
	if os.Getenv("WINGO_DEBUG") != "" {
		log.Printf("place anchor=%+v area=%+v bounds=%+v -> %d,%d", anchor, area, b, x, y)
	}
	a.panel.SetPosition(x-int(popup.Pad[0]), y-int(popup.Pad[1]))
	if os.Getenv("WINGO_DEBUG") != "" {
		d := mygo.Screen.DisplayNearestPoint(pt)
		log.Printf("display %+v after=%+v", d, a.panel.Bounds())
	}
}

func (a *app) makePanel() {
	a.panel = mygo.NewWindow(mygo.WindowOptions{
		Title:         "wingo",
		Panel:         true,
		Hidden:        true,
		Frameless:     true,
		Transparent:   true,
		DisableShadow: true, // the content draws its own rounded panel
		Width:         popup.Width + padX,
		Height:        popup.Height + padY,
		DisableResize: true,
		Content:       ui.View(a.pop.View),
	})
	a.pop.Close = func() { a.pmo.hide() }
	a.panel.OnClose(func(e *mygo.CloseEvent) {
		if !a.quitting {
			e.PreventDefault()
			a.pmo.hide()
		}
	})
	a.panel.OnBlur(func() { a.pmo.hide() })
}

func (a *app) ready() {
	a.firstLogin()
	var err error
	a.tray, err = mygo.NewTray(mygo.TrayOptions{Icon: trayIcon(), ToolTip: "wingo"})
	if err != nil {
		log.Fatal("tray: ", err)
	}
	var accents []*mygo.MenuItem
	for _, ac := range popup.Accents {
		accents = append(accents, &mygo.MenuItem{Label: ac.Name, Type: mygo.MenuItemRadio, Checked: ac.ID == a.pop.Accent,
			Click: func(*mygo.MenuItem, *mygo.Window) {
				a.pop.Accent = ac.ID
				a.lau.Accent = ac.ID
				a.prefs.Accent = ac.ID
				if err := a.prefs.Save(); err != nil {
					log.Print("settings: ", err)
				}
				a.panel.Invalidate()
			}})
	}
	menu := mygo.NewMenu([]*mygo.MenuItem{
		{Label: "開啟監控", Click: func(*mygo.MenuItem, *mygo.Window) { a.togglePopup() }},
		{Label: "開啟啟動器", Accelerator: "Alt+Space", Click: func(*mygo.MenuItem, *mygo.Window) { a.showLauncher("") }},
		{Label: "主色", Submenu: accents},
		{Label: "Win 鍵開啟啟動器", Type: mygo.MenuItemCheckbox, Checked: !a.prefs.NoWinKey,
			Click: func(it *mygo.MenuItem, _ *mygo.Window) {
				a.prefs.NoWinKey = !it.Checked
				if err := a.prefs.Save(); err != nil {
					log.Print("settings: ", err)
				}
				a.setWinKey()
			}},
		{Label: "開機時啟動", Type: mygo.MenuItemCheckbox, Checked: mygo.App.OpenAtLogin(),
			Click: func(it *mygo.MenuItem, _ *mygo.Window) {
				if err := mygo.App.SetOpenAtLogin(it.Checked); err != nil {
					log.Print("login: ", err)
				}
			}},
		mygo.Separator(),
		{Label: "結束 wingo", Role: mygo.RoleQuit},
	})
	a.makePanel()
	a.makeLauncher()
	a.glass = glaze(a.panel, &a.pop.Look)
	a.lglass = glaze(a.lwin, &a.lau.Look)
	a.pmo = newMotion(a.panel, a.glass, &a.pop.Look, popup.Width)
	a.lmo = newMotion(a.lwin, a.lglass, &a.lau.Look, popup.LauncherWidth)
	if err := mygo.GlobalShortcut.Register("Alt+Space", a.toggleLauncher); err != nil {
		log.Print("shortcut: ", err)
	}
	a.setWinKey()
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) { winkey.Stop() })
	a.tray.OnClick(a.togglePopup)
	a.tray.OnRightClick(func() {
		a.pmo.hide()
		a.tray.SetMenu(menu)
		defer a.tray.SetMenu(nil)
		a.tray.PopUpMenu()
	})
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) { a.tray.Destroy() })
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
	})
}

// setWinKey hooks or unhooks the Win key as the settings say.
func (a *app) setWinKey() {
	winkey.Stop()
	if a.prefs.NoWinKey {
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
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	a := &app{pop: popup.New(), prefs: settings.Load()}
	a.pop.Accent = a.prefs.Accent
	if v := os.Getenv("WINGO_ACCENT"); v != "" {
		a.pop.Accent = v
	}
	mygo.App.SetName("wingo")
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
