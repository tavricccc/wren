package main

import "wingo/internal/popup"

// The usage page: the popup expanded on its usage tab.

// showUsage opens the popup expanded on the usage page, or expands it there
// if it is open.
func (a *app) showUsage() {
	if a.pmo.visible() {
		a.panel.Update(func() {
			a.pop.SetView(popup.ViewUsage, false)
		})
		a.pmo.show()
		return
	}
	a.showPopup()
	a.panel.Update(func() {
		a.pop.SetView(popup.ViewUsage, true)
	})
}

// syncUsageShown has the usage service read the agents' logs only while the
// usage page shows.
func (a *app) syncUsageShown() {
	if a.usageSvc != nil {
		open := a.pmo.visible()
		a.usageSvc.SetShown(open, open && a.pop.UsageShown())
	}
}
