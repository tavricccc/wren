// Wingo is a Windows 11 launcher and system monitor that lives in the
// notification area.
package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"log"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"wingo/internal/monitor"
	"wingo/internal/popup"
)

type app struct {
	tray  *mygo.Tray
	panel *mygo.Window // the open popup, or nil
	pop   *popup.Popup
	data  *monitor.Data
}

func (a *app) togglePopup() {
	if a.panel != nil {
		a.panel.Close()
		return
	}
	a.pop.Reset()
	a.pop.Data = a.data
	a.panel = mygo.NewFlyout(mygo.FlyoutOptions{
		Tray:         a.tray,
		Placement:    mygo.PlacementTop,
		Gap:          8,
		Width:        popup.Width,
		Height:       popup.Height,
		Focusable:    true,
		Shadow:       true,
		Vibrancy:     mygo.VibrancyPopover,
		CornerRadius: 12,
		Content:      ui.View(a.pop.View),
	})
	a.pop.Close = a.panel.Close
	a.panel.OnClosed(func() { a.panel = nil })
}

func (a *app) ready() {
	var err error
	a.tray, err = mygo.NewTray(mygo.TrayOptions{Icon: trayIcon(), ToolTip: "wingo"})
	if err != nil {
		log.Fatal("tray: ", err)
	}
	menu := mygo.NewMenu([]*mygo.MenuItem{
		{Label: "開啟監控", Click: func(*mygo.MenuItem, *mygo.Window) { a.togglePopup() }},
		mygo.Separator(),
		{Label: "結束 wingo", Role: mygo.RoleQuit},
	})
	a.tray.OnClick(a.togglePopup)
	a.tray.OnRightClick(func() {
		if a.panel != nil {
			a.panel.Close()
		}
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
			if a.panel != nil {
				a.panel.Update(func() { a.pop.Data = d })
			}
		})
	})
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
	a := &app{pop: popup.New()}
	mygo.App.SetName("wingo")
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.OnSecondInstance(func([]string, string) { a.togglePopup() })
	mygo.App.WhenReady(a.ready)
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
