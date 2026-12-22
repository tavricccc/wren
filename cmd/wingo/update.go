package main

import (
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"

	"wingo/internal/update"
)

const (
	updateFirst = 2 * time.Minute // after the start, to leave signing in alone
	updateEvery = 24 * time.Hour
)

// startUpdates makes the updater and, unless turned off, has it look for a
// new version each day.
func (a *app) startUpdates() {
	cache, err := os.UserCacheDir()
	if err != nil {
		log.Print("update: ", err)
		return
	}
	a.updates = update.New(mygo.App.Version(), filepath.Join(cache, "Wren", "updates"), func(st update.Status) {
		mygo.RunOnMain(func() { a.panel.Update(func() { a.pop.Update = st }) })
	})
	if os.Getenv("WINGO_SHOT") != "" {
		return
	}
	go func() {
		time.Sleep(updateFirst)
		for {
			on := make(chan bool, 1)
			mygo.RunOnMain(func() { on <- !a.prefs.NoUpdateCheck })
			if <-on {
				if v := a.updates.Check(); v != "" {
					mygo.RunOnMain(func() { a.notifyUpdate(v) })
				}
			}
			time.Sleep(updateEvery)
		}
	}()
}

func (a *app) notifyUpdate(version string) {
	n := mygo.NewNotification(mygo.NotificationOptions{
		ID: "update", Title: "Wren " + version + " 可以更新了", Body: "點這裡到設定下載並安裝", Silent: true,
	})
	n.OnClick(a.showSettings)
	if err := n.Show(); err != nil {
		log.Print("update: ", err)
	}
}

func (a *app) checkUpdate() {
	if a.updates != nil {
		go a.updates.Check()
	}
}

func (a *app) installUpdate() {
	if a.updates == nil {
		return
	}
	go func() {
		if a.updates.Install() {
			mygo.RunOnMain(func() { mygo.App.Quit() })
		}
	}()
}
