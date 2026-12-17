package main

import (
	"fmt"
	"log"
	"os"
	"time"

	"github.com/egoist/mygo"
)

// With WINGO_SHOT=<file.png>, wingo opens the popup (or launcher / tray menu),
// saves a capture of it and quits: for checking the layout without clicking.
func (a *app) maybeShot() {
	out := os.Getenv("WINGO_SHOT")
	if out == "" {
		return
	}
	go func() {
		time.Sleep(time.Duration(envInt("WINGO_SHOT_INIT", 2500)) * time.Millisecond)
		win := a.panel
		q, launch := os.LookupEnv("WINGO_LAUNCH")
		trayMenu := os.Getenv("WINGO_TRAY_MENU") != ""
		openSettings := os.Getenv("WINGO_SETTINGS") != ""
		dashboard := os.Getenv("WINGO_DASH") != ""
		mygo.RunOnMain(func() {
			switch {
			case launch && a.lwin != nil:
				win = a.lwin
				a.showLauncher(q)
			case trayMenu:
				win = a.trayWin
				a.showTrayMenu()
			case openSettings:
				a.showSettings()
			case dashboard:
				a.showUsage()
				a.panel.Update(func() {
					a.pop.Dash.SetView(envInt("WINGO_DASH_RANGE", 1)-1, envInt("WINGO_DASH_DIM", 1)-1, envInt("WINGO_DASH_METRIC", 1)-1, envInt("WINGO_DASH_MODE", 1)-1)
				})
			default:
				a.togglePopup()
				a.panel.Update(func() { a.pop.SetView(envInt("WINGO_VIEW", 1)-1, true) })
				a.pop.SetSort(envInt("WINGO_SORT", 1) - 1)
				if os.Getenv("WINGO_EXPAND") != "" {
					a.panel.Update(func() { a.pop.SetExpanded(true, true) })
				}
			}
		})
		time.Sleep(time.Duration(envInt("WINGO_SHOT_WAIT", 1800)) * time.Millisecond)
		if name := os.Getenv("WINGO_SELECT"); name != "" {
			mygo.RunOnMain(func() { a.panel.Update(func() { a.pop.SelectName(name) }) })
			time.Sleep(600 * time.Millisecond)
		}
		mygo.RunOnMain(func() {
			png, err := win.CapturePage()
			if err != nil {
				log.Print("shot: ", err)
			} else {
				_ = os.WriteFile(out, png, 0o644)
			}
			if os.Getenv("WINGO_SHOT_KEEP") == "" {
				mygo.App.Quit()
			}
		})
	}()
}

func envInt(k string, d int) int {
	var n int
	if _, err := fmtSscan(os.Getenv(k), &n); err != nil || n <= 0 {
		return d
	}
	return n
}

func fmtSscan(s string, n *int) (int, error) { return fmt.Sscan(s, n) }
