package popup

import (
	"strconv"

	"github.com/egoist/mygo/ui"
)

// The tray menu's panel, inside TrayMenuShell's room for its shadow: as
// wide as this and as tall as its items, at most TrayMenuMaxHeight.
const (
	TrayMenuWidth     = 216
	TrayMenuMaxHeight = 200

	trayMenuPad, trayMenuRowH, trayMenuGap, trayMenuDivH = 6, 34, 2, 7
)

// TrayMenuItem describes one actionable row in the custom glass tray menu.
type TrayMenuItem struct {
	ID      string
	Label   string
	Hint    string
	Icon    *ui.SVG
	Danger  bool
	Divider bool // draw a hairline separator above this item
	Action  func()
}

// TrayMenu is the custom frosted-glass right-click menu for the system tray.
type TrayMenu struct {
	Look
	Close      func()
	OnMonitor  func()
	OnUsage    func()
	OnLauncher func()
	OnSettings func()
	OnQuit     func()
	HotkeyHint func() string
	NoLauncher func() bool // the launcher is turned off: no item for it

	sel int // -1 = none selected
}

// Height is the panel's height for the items shown.
func (m *TrayMenu) Height() int {
	items := m.items()
	kids := len(items)
	h := 2*trayMenuPad + len(items)*trayMenuRowH
	for _, it := range items {
		if it.Divider {
			kids++
			h += trayMenuDivH
		}
	}
	return h + (kids-1)*trayMenuGap
}

func NewTrayMenu() *TrayMenu { return &TrayMenu{sel: -1} }

// Reset clears keyboard focus highlight before opening.
func (m *TrayMenu) Reset() { m.sel = -1 }

func (m *TrayMenu) items() []TrayMenuItem {
	hint := ""
	if m.HotkeyHint != nil {
		hint = m.HotkeyHint()
	}
	items := []TrayMenuItem{
		{ID: "monitor", Label: "監控", Icon: svgMonitor, Action: m.OnMonitor},
		{ID: "usage", Label: "用量", Icon: svgChart, Action: m.OnUsage},
	}
	if m.NoLauncher == nil || !m.NoLauncher() {
		items = append(items, TrayMenuItem{ID: "launcher", Label: "啟動器", Hint: hint, Icon: svgSearch, Action: m.OnLauncher})
	}
	return append(items,
		TrayMenuItem{ID: "settings", Label: "設定…", Hint: "Ctrl+,", Icon: svgGear, Action: m.OnSettings},
		TrayMenuItem{ID: "quit", Label: "結束", Icon: svgPower, Danger: true, Divider: true, Action: m.OnQuit},
	)
}

func (m *TrayMenu) View(c *ui.Context) {
	pal := m.Look.palette(c)
	items := m.items()
	n := len(items)

	c.Root().Background(ui.Transparent)

	if c.Shortcut(0, ui.KeyEscape) {
		if m.Close != nil {
			m.Close()
		}
		return
	}
	if c.Shortcut(0, ui.KeyDown) && n > 0 {
		if m.sel < 0 {
			m.sel = 0
		} else {
			m.sel = (m.sel + 1) % n
		}
	}
	if c.Shortcut(0, ui.KeyUp) && n > 0 {
		if m.sel < 0 {
			m.sel = n - 1
		} else {
			m.sel = (m.sel - 1 + n) % n
		}
	}
	if c.Shortcut(0, ui.KeyHome) && n > 0 {
		m.sel = 0
	}
	if c.Shortcut(0, ui.KeyEnd) && n > 0 {
		m.sel = n - 1
	}
	if (c.Shortcut(0, ui.KeyEnter) || c.Shortcut(0, ui.KeySpace)) && m.sel >= 0 && m.sel < n {
		act := items[m.sel].Action
		if m.Close != nil {
			m.Close()
		}
		if act != nil {
			act()
		}
		return
	}

	root := frame(c, TrayMenuShell, pal, m.Dim, m.Close).Padding(6).Gap(2).FontSize(13)

	root.Children(func() {
		for i, it := range items {
			if it.Divider {
				ui.Box(c).Height(1).Margin(3, 8).Background(pal.cardBorder)
			}
			row := ui.Row(c.Key("tm_" + strconv.Itoa(i) + "_" + it.ID)).Height(34).PaddingX(10).Gap(9).Radius(10).
				AlignItems(ui.Center).Cursor(ui.CursorPointer)
			hov := row.Hovered()
			if hov {
				m.sel = i
			}
			active := m.sel == i
			if active {
				if it.Danger {
					row.Background(pal.dangerBg)
				} else {
					row.Background(pal.rowSel)
				}
			}
			row.Children(func() {
				icCol := pal.muted
				txtCol := pal.text
				if it.Danger {
					if active {
						icCol, txtCol = pal.danger, pal.danger
					} else {
						icCol = pal.danger.Alpha(0.8)
					}
				} else if active {
					icCol = pal.accent
				}
				if it.Icon != nil {
					ui.Icon(c, it.Icon).Size(15, 15).TextColor(icCol)
				}
				ui.Text(c, it.Label).FontSize(13).FontWeight(500).TextColor(txtCol).Grow(1).SingleLine()
				if it.Hint != "" {
					ui.Text(c, it.Hint).FontFeatures("tnum").FontSize(10.5).TextColor(pal.muted).SingleLine()
				}
			})
			if row.Clicked() {
				act := it.Action
				if m.Close != nil {
					m.Close()
				}
				if act != nil {
					act()
				}
			}
		}
	})
}
