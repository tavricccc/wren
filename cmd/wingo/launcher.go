package main

import (
	"log"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"wingo/internal/launcher"
	"wingo/internal/monitor"
	"wingo/internal/popup"
)

// The launcher window: a search box over results, centered in the upper
// part of the display under the pointer, growing with its content.

func (a *app) makeLauncher() {
	a.usage = launcher.LoadUsage()
	a.index = launcher.NewIndex(a.usage)
	a.lau = popup.NewLauncher()
	a.lau.Index, a.lau.Usage, a.lau.Accent = a.index, a.usage, a.pop.Accent
	a.lau.Data = func() *monitor.Data { return a.data }
	a.lwin = mygo.NewWindow(mygo.WindowOptions{
		Title:         "wingo",
		Panel:         true,
		Hidden:        true,
		Frameless:     true,
		Transparent:   true,
		DisableShadow: true, // the content draws its own rounded panel
		Width:         popup.LauncherWidth,
		Height:        120,
		DisableResize: true,
		Content:       ui.View(a.lau.View),
	})
	a.lau.Hide = a.lwin.Hide
	a.lau.Post = func(fn func()) { mygo.RunOnMain(func() { a.lwin.Update(fn) }) }
	a.lau.Resize = func(h int) {
		mygo.RunOnMain(func() {
			a.lwin.SetContentSize(popup.LauncherWidth, h)
			if a.lglass != nil {
				a.lglass.Sync()
			}
		})
	}
	a.lwin.OnClose(func(e *mygo.CloseEvent) {
		if !a.quitting {
			e.PreventDefault()
			a.lwin.Hide()
		}
	})
	a.lwin.OnBlur(a.lwin.Hide)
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
}

func (a *app) toggleLauncher() {
	if a.lwin.IsVisible() {
		a.lwin.Hide()
		return
	}
	a.showLauncher("")
}

func (a *app) showLauncher(q string) {
	a.panel.Hide()
	a.lwin.Update(func() {
		a.lau.Reset()
		a.lau.Accent = a.pop.Accent
		a.lau.SetQuery(q)
	})
	pt := mygo.Screen.CursorScreenPoint()
	area := mygo.Screen.DisplayNearestPoint(pt).WorkArea
	a.lwin.SetPosition(area.X+(area.Width-popup.LauncherWidth)/2, area.Y+area.Height/5)
	a.lwin.Show()
	a.lwin.Focus()
	if time.Since(a.indexedAt) > 5*time.Minute {
		go a.reindex() // new apps since
	}
}
