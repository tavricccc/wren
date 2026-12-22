package main

import (
	"log"
	"os"

	"github.com/egoist/mygo"

	"wingo/internal/popup"
	"wingo/internal/settings"
	"wingo/internal/usage"
)

func (a *app) dataConfig() usage.DataConfig {
	extra := make([]usage.ExtraDir, len(a.prefs.ExtraDirs))
	for i, e := range a.prefs.ExtraDirs {
		extra[i] = usage.ExtraDir{Client: e.Client, Path: e.Path}
	}
	return usage.DataConfig{
		AgentDirs:       a.prefs.AgentDirs,
		ExtraDirs:       extra,
		ClaudeConfigDir: a.prefs.ClaudeConfigDirs,
		Devices:         a.prefs.Devices,
		Share:           a.prefs.Share,
		Dir:             settings.Dir(),
	}
}

func (a *app) makeSettingsHost() *popup.SettingsHost {
	return &popup.SettingsHost{
		Prefs:         &a.prefs,
		Version:       mygo.App.Version(),
		CheckUpdate:   a.checkUpdate,
		InstallUpdate: a.installUpdate,
		OpenURL:       func(url string) { _ = mygo.Shell.OpenExternal(url) },
		Save: func() {
			a.savePrefs()
			a.restyle()
		},
		SetTheme: func(theme string) {
			mygo.Theme.SetSource(mygo.ThemeSource(theme))
		},
		SetAccent: func(accent string) {
			a.pop.Accent = accent
			if a.lau != nil {
				a.lau.Accent = accent
			}
			if a.trayMenu != nil {
				a.trayMenu.Accent = accent
			}
		},
		SetFont: func(font string) {
			popup.SetFont(font)
		},
		SetNetBits: func(bits bool) {
			popup.NetBits = bits
		},
		OpenAtLogin: func() bool {
			return mygo.App.OpenAtLogin()
		},
		SetOpenAtLogin: func(on bool) error {
			err := mygo.App.SetOpenAtLogin(on)
			if err != nil {
				log.Print("login: ", err)
			}
			return err
		},
		SetNoHotkey: func(bool) {
			a.registerHotkey()
		},
		TrySetHotkey: func(acc string) error {
			if err := mygo.GlobalShortcut.Register(acc, func() {}); err != nil {
				return err
			}
			mygo.GlobalShortcut.Unregister(acc)
			return nil
		},
		UnregisterHotkey: func() {
			mygo.GlobalShortcut.Unregister(a.prefs.Hotkey)
		},
		RegisterHotkey: func() {
			a.registerHotkey()
		},
		SetNoWinKey: func(bool) {
			a.setWinKey()
		},
		SetLauncher: func(bool) {
			a.setLauncher()
		},
		PickFolder: func(title, initial string, done func(path string)) {
			// Pause blur-hide while the native folder dialog owns focus.
			a.dialogOpen = true
			go func() {
				def := initial
				if st, err := os.Stat(def); err != nil || !st.IsDir() {
					def = ""
				}
				paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
					Parent:      a.panel,
					Title:       title,
					DefaultPath: def,
					Directory:   true,
				})
				mygo.RunOnMain(func() {
					a.dialogOpen = false
					if err == nil && len(paths) > 0 && paths[0] != "" {
						a.panel.Update(func() { done(paths[0]) })
					}
					if a.pmo.visible() {
						a.panel.Focus()
					}
				})
			}()
		},
		ApplyAgentData: func() {
			if a.usageSvc != nil {
				a.usageSvc.UpdateConfig(a.dataConfig())
			}
		},
		PairOpen:     func(invite string) { a.usageSvc.PairOpen(invite) },
		PairConfirm:  func() { a.usageSvc.PairConfirm() },
		PairCancel:   func() { a.usageSvc.PairCancel() },
		RemoveDevice: func(key string) { a.usageSvc.RemoveDevice(key) },

		SetSharing:      func(on bool) { a.usageSvc.SetSharing(on) },
		LeaveGroup:      func() { a.usageSvc.LeaveGroup() },
		SetShareAddress: func(ip string) { a.usageSvc.SetShareAddress(ip) },
		CreateInvite: func() {
			a.usageSvc.CreateInvite(func(url string) {
				mygo.RunOnMain(func() { mygo.Clipboard.WriteText(url) })
			})
		},
		CopyInvite:    func(url string) { mygo.Clipboard.WriteText(url) },
		CancelInvite:  func() { a.usageSvc.CancelInvite() },
		AnswerRequest: func(id string, approve bool) { a.usageSvc.AnswerRequest(id, approve) },
		RevokeGrant:   func(id string) { a.usageSvc.RevokeGrant(id) },

		ValidateClaudeDir: func(candidate string, existing []string, done func(reason string)) {
			go func() {
				reason, err := usage.ValidateClaudeConfigDir(candidate, existing)
				if err != nil {
					reason = err.Error()
				}
				mygo.RunOnMain(func() {
					a.panel.Update(func() { done(reason) })
				})
			}()
		},
	}
}

func (a *app) showSettings() {
	a.tmo.hide()
	a.lmo.hide()
	if a.pmo.visible() {
		a.panel.Update(func() { a.pop.OpenSettings() })
		a.panel.Focus()
		return
	}
	a.panel.Update(func() {
		a.pop.ResetToSettings()
		a.pop.Data = a.data
		a.pop.Usage = a.usageSnap
	})
	if !a.panel.IsVisible() {
		a.place()
	}
	a.pmo.show()
}

func (a *app) savePrefs() {
	if err := a.prefs.Save(); err != nil {
		log.Print("settings: ", err)
	}
}

// restyle redraws all glass panels after a change of look.
func (a *app) restyle() {
	if a.panel != nil {
		a.panel.Invalidate()
	}
	if a.lwin != nil {
		a.lwin.Invalidate()
	}
	if a.trayWin != nil {
		a.trayWin.Invalidate()
	}
}

// registerHotkey binds the launcher to the chosen combo.
func (a *app) registerHotkey() {
	mygo.GlobalShortcut.UnregisterAll()
	if a.prefs.NoLauncher || a.prefs.NoHotkey {
		return
	}
	if err := mygo.GlobalShortcut.Register(a.prefs.Hotkey, a.toggleLauncher); err != nil {
		log.Print("shortcut: ", err)
	}
}
