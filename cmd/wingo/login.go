package main

import (
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
)

// installed reports whether this wingo runs from where the installer puts
// it, %LOCALAPPDATA%\Programs, rather than from a build of the repo.
func installed() bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	progs := filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs") + string(filepath.Separator)
	return strings.HasPrefix(strings.ToLower(exe), strings.ToLower(progs))
}

// firstLogin turns on opening at login the first time the installed app
// runs; after that the tray menu's checkbox decides.
func (a *app) firstLogin() {
	if a.prefs.LoginSeen || !installed() {
		return
	}
	if err := mygo.App.SetOpenAtLogin(true); err != nil {
		log.Print("login: ", err)
		return
	}
	a.prefs.LoginSeen = true
	if err := a.prefs.Save(); err != nil {
		log.Print("settings: ", err)
	}
}
