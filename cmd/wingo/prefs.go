package main

import (
	"log"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"wingo/internal/popup"
)

// The settings window: accent, font, network unit, opening at login and
// the launcher's keys.

const defaultFont = "預設"

type prefsView struct {
	a         *app
	fonts     []string
	recording bool   // the shortcut field has focus and takes the next combo
	keyErr    string // why the last combo could not be registered
}

func (a *app) makePrefs() {
	v := &prefsView{a: a}
	a.prefsWin = mygo.NewWindow(mygo.WindowOptions{
		Title:         "wingo 設定",
		Hidden:        true,
		Width:         440,
		Height:        420,
		DisableResize: true,
		Content:       ui.View(v.view),
	})
	a.prefsWin.OnClose(func(e *mygo.CloseEvent) {
		if !a.quitting {
			e.PreventDefault()
			a.prefsWin.Hide()
		}
	})
}

func (a *app) showPrefs() {
	a.pmo.hide()
	a.lmo.hide()
	if !a.prefsWin.IsVisible() {
		a.prefsWin.Center()
	}
	a.prefsWin.Show()
	a.prefsWin.Focus()
}

func (a *app) savePrefs() {
	if err := a.prefs.Save(); err != nil {
		log.Print("settings: ", err)
	}
}

// restyle redraws both panels after a change of look.
func (a *app) restyle() {
	a.panel.Invalidate()
	a.lwin.Invalidate()
}

func (v *prefsView) view(c *ui.Context) {
	a := v.a
	dark := c.Theme().Dark
	c.Root().Padding(20, 24)
	ui.Column(c).Gap(4).Font(popup.Font()).Children(func() {
		row := func(label string, control func()) {
			ui.Row(c.Key(label)).AlignItems(ui.Center).Gap(16).MinHeight(48).Children(func() {
				ui.Text(c, label).Grow(1)
				control()
			})
		}

		row("外觀", func() {
			themes := []string{"", "light", "dark"}
			sel := max(0, slices.Index(themes, a.prefs.Theme))
			if ui.Segmented(c, &sel, "系統", "淺色", "深色").Changed() {
				a.prefs.Theme = themes[sel]
				mygo.Theme.SetSource(mygo.ThemeSource(a.prefs.Theme))
				a.savePrefs()
				a.restyle()
			}
		})

		row("主色", func() {
			ui.Row(c).Gap(8).Children(func() {
				for _, ac := range popup.Accents {
					col := ui.Hex(ac.Light)
					if dark {
						col = ui.Hex(ac.Dark)
					}
					dot := ui.Box(c.Key("ac"+ac.ID)).Size(22, 22).Radius(11).Background(col).Cursor(ui.CursorPointer).Tooltip(ac.Name)
					if ac.ID == a.prefs.Accent {
						dot.Border(2, c.Theme().Text)
					}
					if dot.Clicked() {
						a.prefs.Accent, a.pop.Accent, a.lau.Accent = ac.ID, ac.ID, ac.ID
						a.savePrefs()
						a.restyle()
					}
				}
			})
		})

		row("字體", func() {
			if v.fonts == nil {
				v.fonts = []string{defaultFont}
				for _, f := range ui.FontFamilies() {
					if !f.Monospaced {
						v.fonts = append(v.fonts, f.Name)
					}
				}
			}
			cur := a.prefs.Font
			if cur == "" {
				cur = defaultFont
			}
			if ui.Select(c, &cur, v.fonts).Width(200).Changed() {
				if cur == defaultFont {
					cur = ""
				}
				a.prefs.Font = cur
				popup.SetFont(cur)
				a.savePrefs()
				a.restyle()
			}
		})

		row("網路單位", func() {
			sel := 0
			if a.prefs.NetBits {
				sel = 1
			}
			if ui.Segmented(c, &sel, "MB/s", "Mb/s").Changed() {
				a.prefs.NetBits = sel == 1
				popup.NetBits = a.prefs.NetBits
				a.savePrefs()
				a.restyle()
			}
		})

		row("開機時啟動", func() {
			on := mygo.App.OpenAtLogin()
			if ui.Switch(c, &on).Changed() {
				if err := mygo.App.SetOpenAtLogin(on); err != nil {
					log.Print("login: ", err)
				}
			}
		})

		row("啟動器快捷鍵", func() {
			ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
				if !a.prefs.NoHotkey {
					v.hotkeyField(c)
				}
				// one way to open the launcher always stays
				on := !a.prefs.NoHotkey
				sw := ui.Switch(c, &on).Disabled(on && a.prefs.NoWinKey)
				if sw.Changed() {
					a.prefs.NoHotkey = !on
					a.savePrefs()
					a.registerHotkey()
				}
			})
		})

		row("Win 鍵開啟啟動器", func() {
			on := !a.prefs.NoWinKey
			if ui.Switch(c, &on).Disabled(on && a.prefs.NoHotkey).Changed() {
				a.prefs.NoWinKey = !on
				a.savePrefs()
				a.setWinKey()
			}
		})

		if v.keyErr != "" {
			ui.Text(c, v.keyErr).FontSize(12).TextColor(ui.Hex("#e5484d"))
		}
	})
}

// hotkeyField shows the launcher's shortcut; clicked, it takes the next
// combo of modifiers and a key. Esc leaves it as it was.
func (v *prefsView) hotkeyField(c *ui.Context) {
	a := v.a
	th := c.Theme()
	f := ui.Box(c.Key("hotkey")).Focusable().MinWidth(140).Padding(6, 12).Radius(8).
		Border(1, th.Text.Alpha(0.15)).Cursor(ui.CursorPointer).Center()
	if v.recording && !f.Focused() {
		v.stopRecording()
	}
	label := strings.ReplaceAll(a.prefs.Hotkey, "+", " + ")
	if v.recording {
		label = "按下新的組合鍵"
		if acc, ok := combo(c); ok {
			if err := mygo.GlobalShortcut.Register(acc, func() {}); err != nil {
				v.keyErr = acc + " 無法使用：" + err.Error()
			} else {
				mygo.GlobalShortcut.Unregister(acc)
				a.prefs.Hotkey = acc
				a.savePrefs()
			}
			v.stopRecording()
		} else if c.KeyDown(ui.KeyEscape) {
			v.stopRecording()
		}
	}
	focused := v.recording
	f.Children(func() {
		t := ui.Text(c, label).FontSize(13)
		if focused {
			t.TextColor(th.Text.Alpha(0.5))
		}
	})
	if f.Clicked() && !v.recording {
		f.Focus()
		// let the current combo reach the field rather than open the launcher
		mygo.GlobalShortcut.Unregister(a.prefs.Hotkey)
		v.recording, v.keyErr = true, ""
	}
}

func (v *prefsView) stopRecording() {
	v.recording = false
	v.a.registerHotkey()
}

// combo is the accelerator of the keys held now: at least one modifier
// and one other key.
func combo(c *ui.Context) (string, bool) {
	m := c.Modifiers()
	if m == 0 {
		return "", false
	}
	for _, k := range c.KeysDown() {
		name := keyName(k)
		if name == "" {
			continue
		}
		var parts []string
		for _, mod := range []struct {
			m    ui.Modifiers
			name string
		}{{ui.Ctrl, "Ctrl"}, {ui.Alt, "Alt"}, {ui.Shift, "Shift"}, {ui.Super, "Super"}} {
			if m&mod.m != 0 {
				parts = append(parts, mod.name)
			}
		}
		if len(parts) == 1 && parts[0] == "Shift" {
			return "", false // Shift alone would steal typing
		}
		return strings.Join(append(parts, name), "+"), true
	}
	return "", false
}

func keyName(k ui.Key) string {
	switch {
	case k >= ui.KeyA && k <= ui.KeyZ:
		return string(rune('A' + k - ui.KeyA))
	case k >= ui.Key0 && k <= ui.Key9:
		return string(rune('0' + k - ui.Key0))
	case k >= ui.KeyF1 && k <= ui.KeyF12:
		return "F" + strconv.Itoa(int(k-ui.KeyF1)+1)
	}
	return map[ui.Key]string{
		ui.KeySpace: "Space", ui.KeyEnter: "Enter", ui.KeyTab: "Tab",
		ui.KeyUp: "Up", ui.KeyDown: "Down", ui.KeyLeft: "Left", ui.KeyRight: "Right",
		ui.KeyHome: "Home", ui.KeyEnd: "End", ui.KeyPageUp: "PageUp", ui.KeyPageDown: "PageDown",
		ui.KeyInsert: "Insert", ui.KeyDelete: "Delete", ui.KeyBackquote: "`",
	}[k]
}

// registerHotkey binds the launcher to the chosen combo.
func (a *app) registerHotkey() {
	mygo.GlobalShortcut.UnregisterAll()
	if a.prefs.NoHotkey {
		return
	}
	if err := mygo.GlobalShortcut.Register(a.prefs.Hotkey, a.toggleLauncher); err != nil {
		log.Print("shortcut: ", err)
	}
}
