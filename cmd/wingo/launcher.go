package main

import (
	"log"
	"os"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"wingo/internal/launcher"
	"wingo/internal/monitor"
	"wingo/internal/popup"
)

// The launcher window: a search box over results, centered in the upper
// part of the display under the pointer. The window keeps its largest size
// and the panel grows and shrinks with its content inside it.

// setLauncher turns the launcher on or off as the settings say: on, it is
// made the first time and gets its hotkey and Win key; off, it hides and
// lets go of both.
func (a *app) setLauncher() {
	if !a.prefs.NoLauncher && a.lau == nil {
		a.makeLauncher()
		a.lmo = newMotion(a.lwin, &a.lau.Look, popup.LauncherShell, popup.LauncherWidth)
		a.lmo.onHidden = a.trimSoon
	}
	if a.prefs.NoLauncher {
		a.lmo.hideNow()
	}
	if os.Getenv("WINGO_SHOT") == "" {
		a.registerHotkey()
		a.setWinKey()
	}
}

func (a *app) makeLauncher() {
	a.usage = launcher.LoadUsage()
	a.index = launcher.NewIndex(a.usage)
	a.lau = popup.NewLauncher(launcherIconPx())
	a.lau.Index, a.lau.Usage, a.lau.Accent = a.index, a.usage, a.pop.Accent
	a.lau.Memory = launcher.LoadMemory()
	a.lau.Data = func() *monitor.Data { return a.data }
	a.lwin = mygo.NewWindow(mygo.WindowOptions{
		Title:         "Wren",
		Panel:         true,
		Hidden:        true,
		Frameless:     true,
		Transparent:   true,
		DisableShadow: true,
		Width:         popup.LauncherWidth + popup.LauncherShell.PadX(),
		Height:        popup.LauncherMaxHeight + popup.LauncherShell.PadY(),
		DisableResize: true,
		Content:       ui.View(a.lau.View),
	})
	a.lau.Hide = func() { a.lmo.hide() }
	a.lau.HideNow = func() { a.lmo.hideNow() }
	a.lau.Post = func(fn func()) { mygo.RunOnMain(func() { a.lwin.Update(fn) }) }
	// The window stays at its largest; only the panel takes the mouse, so
	// clicks around it reach what is behind.
	a.lau.Resize = func(h int) {
		sh := popup.LauncherShell
		a.lwin.SetInputRegion([]mygo.Rectangle{{X: int(sh.Pad[0]), Y: int(sh.Pad[1]), Width: popup.LauncherWidth, Height: max(h, 1)}})
	}
	a.lwin.OnClose(func(e *mygo.CloseEvent) {
		if !a.quitting {
			e.PreventDefault()
			a.lmo.hide()
		}
	})
	a.lwin.OnBlur(func() { a.lmo.hide() })
	mygo.Screen.OnDisplaysChanged(func() { a.lau.SetIconPx(launcherIconPx()) })
	go a.reindex()
}

// reindex rebuilds the app index off the main thread.
func (a *app) reindex() {
	t := time.Now()
	if err := a.index.Build(); err != nil {
		log.Print("index: ", err)
	}
	a.indexedAt = time.Now()
	log.Printf("index: %d items in %v", a.index.Len(), time.Since(t).Round(time.Millisecond))
	a.warmLauncher()
}

func (a *app) toggleLauncher() {
	if a.lau != nil && !a.prefs.NoLauncher {
		a.lmo.toggle(func() { a.showLauncher("") })
	}
}

func (a *app) showLauncher(q string) {
	if a.lau == nil || a.prefs.NoLauncher {
		return
	}
	a.pmo.hide()
	a.tmo.hide()
	a.lwin.Update(func() {
		a.lau.Reset()
		a.lau.Accent = a.pop.Accent
		a.lau.SetQuery(q)
	})
	pt := mygo.Screen.CursorScreenPoint()
	area := mygo.Screen.DisplayNearestPoint(pt).WorkArea
	if !a.lwin.IsVisible() {
		x := area.X + (area.Width-popup.LauncherWidth)/2
		y := area.Y + area.Height/5
		a.lmo.setAnchor(x, y, -14)
		a.lwin.SetPosition(x-int(popup.LauncherShell.Pad[0]), y-int(popup.LauncherShell.Pad[1]))
	}
	a.lmo.show()
	if time.Since(a.indexedAt) > 5*time.Minute {
		go a.reindex() // new apps since
	}
}
