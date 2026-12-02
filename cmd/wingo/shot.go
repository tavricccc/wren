package main

import (
	"fmt"
	"log"
	"os"
	"time"

	"github.com/egoist/mygo"
)

// With WINGO_SHOT=<file.png>, wingo opens the popup, saves a capture of it
// and quits: for checking the layout without clicking.
func (a *app) maybeShot() {
	out := os.Getenv("WINGO_SHOT")
	if out == "" {
		return
	}
	go func() {
		time.Sleep(2500 * time.Millisecond)
		win := a.panel
		q, launch := os.LookupEnv("WINGO_LAUNCH") // the launcher, with this query
		mygo.RunOnMain(func() {
			if launch {
				win = a.lwin
				a.showLauncher(q)
				return
			}
			a.togglePopup()
			a.pop.SetView(envInt("WINGO_VIEW", 1) - 1)
			a.pop.SetSort(envInt("WINGO_SORT", 1) - 1)
		})
		time.Sleep(time.Duration(envInt("WINGO_SHOT_WAIT", 1500)) * time.Millisecond)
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
