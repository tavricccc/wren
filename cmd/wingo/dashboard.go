package main

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"wingo/internal/popup"
)

// The usage dashboard: a wide window of its own, centered on the display
// under the pointer, that stays open until closed.

func (a *app) makeDashboard() {
	a.dash = popup.NewDashboard()
	a.dash.Accent = a.pop.Accent
	a.dash.OnRefresh = func() {
		if a.usageSvc != nil {
			a.usageSvc.RefreshNow()
		}
	}
	a.dwin = mygo.NewWindow(mygo.WindowOptions{
		Title:         "wingo 用量",
		Hidden:        true,
		Frameless:     true,
		Transparent:   true,
		DisableShadow: true,
		Width:         popup.DashboardWidth + popup.DashboardShell.PadX(),
		Height:        popup.DashboardHeight + popup.DashboardShell.PadY(),
		DisableResize: true,
		Content:       ui.View(a.dash.View),
	})
	a.dash.Close = func() { a.dmo.hide() }
	a.dwin.OnClose(func(e *mygo.CloseEvent) {
		if !a.quitting {
			e.PreventDefault()
			a.dmo.hide()
		}
	})
	a.dmo = newMotion(a.dwin, &a.dash.Look, popup.DashboardShell, popup.DashboardWidth)
	a.dmo.onShow = func() { a.usageSvc.SetShown("dashboard", true) }
	a.dmo.onHide = func() { a.usageSvc.SetShown("dashboard", false) }
}

func (a *app) showDashboard() {
	a.pmo.hide()
	a.tmo.hide()
	a.lmo.hide()
	a.dwin.Update(func() {
		a.dash.Reset()
		a.dash.Accent = a.pop.Accent
		a.dash.Usage = a.usageSnap
	})
	if !a.dwin.IsVisible() {
		area := mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint()).WorkArea
		x := area.X + (area.Width-popup.DashboardWidth)/2
		y := area.Y + max(0, (area.Height-popup.DashboardHeight)/2)
		a.dmo.setAnchor(x, y, 12)
	}
	a.dmo.show()
}
