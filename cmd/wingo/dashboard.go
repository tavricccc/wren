package main

// The usage page: the popup expanded on its usage tab.

// showUsage opens the popup expanded on the usage page, or expands it there
// if it is open.
func (a *app) showUsage() {
	if a.pmo.visible() {
		a.panel.Update(func() {
			a.pop.SetView(4, false)
		})
		a.pmo.show()
		return
	}
	a.showPopup()
	a.panel.Update(func() {
		a.pop.SetView(4, true)
	})
}

// syncUsageShown has the usage service fetch the usage page's messages
// while the page can show: the popup open and expanded.
func (a *app) syncUsageShown() {
	if a.usageSvc != nil {
		a.usageSvc.SetShown("dashboard", a.pmo.visible() && a.pop.Expanded())
	}
}
