package main

import (
	"log"
	"math"
	"os"
	"runtime/debug"
	"time"

	"github.com/egoist/mygo"

	"wingo/internal/popup"
)

// trimAfter is how long Wren waits with every window closed before it gives
// unused memory back, so that opening one again soon stays quick.
const trimAfter = 10 * time.Second

// trimSoon returns the memory that drawing windows or preloading icons left
// unused to Windows, once no window has been open for a while. Go would keep
// it for the next time. Main thread only.
func (a *app) trimSoon() {
	if a.trim != nil {
		a.trim.Stop()
	}
	a.trim = time.AfterFunc(trimAfter, func() {
		mygo.RunOnMain(func() {
			if a.quitting || a.pmo.visible() || a.lmo.visible() || a.tmo.visible() {
				return // closing that window trims
			}
			go func() {
				t := time.Now()
				debug.FreeOSMemory()
				if os.Getenv("WINGO_DEBUG") != "" {
					log.Printf("memory: trimmed in %v", time.Since(t).Round(time.Millisecond))
				}
			}()
		})
	})
}

// launcherIconPx is the size in pixels the launcher's icons need on the
// sharpest display. Asking for more is costly: for large icons the Windows
// shell can keep a 256 px copy of each in this process, 38 MB for 150 apps.
func launcherIconPx() int {
	scale := 1.0
	for _, d := range mygo.Screen.Displays() {
		scale = max(scale, d.ScaleFactor)
	}
	return int(math.Ceil(popup.LauncherIconSize * scale))
}
