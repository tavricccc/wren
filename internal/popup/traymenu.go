package popup

import (
	"strconv"

	"github.com/egoist/mygo/ui"
)

const (
	TrayMenuRadius = 22
	TrayMenuWidth  = 216
	TrayMenuHeight = 162
)

// TrayMenuPad is the shadow room around the tray menu window.
var TrayMenuPad = [4]float32{22, 16, 22, 30}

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
	OnLauncher func()
	OnSettings func()
	OnQuit     func()
	HotkeyHint func() string

	sel int // -1 = none selected
}

func NewTrayMenu() *TrayMenu { return &TrayMenu{sel: -1} }

// Reset clears keyboard focus highlight before opening.
func (m *TrayMenu) Reset() { m.sel = -1 }

func (m *TrayMenu) items() []TrayMenuItem {
	hint := ""
	if m.HotkeyHint != nil {
		hint = m.HotkeyHint()
	}
	return []TrayMenuItem{
		{ID: "monitor", Label: "監控", Icon: svgMonitor, Action: m.OnMonitor},
		{ID: "launcher", Label: "啟動器", Hint: hint, Icon: svgSearch, Action: m.OnLauncher},
		{ID: "settings", Label: "設定…", Hint: "Ctrl+,", Icon: svgGear, Action: m.OnSettings},
		{ID: "quit", Label: "結束", Icon: svgPower, Danger: true, Divider: true, Action: m.OnQuit},
	}
}

func (m *TrayMenu) View(c *ui.Context) {
	pal := m.Look.palette(c)
	items := m.items()
	n := len(items)

	win := c.Root().Background(ui.Transparent).Padding(TrayMenuPad[1], TrayMenuPad[2], TrayMenuPad[3], TrayMenuPad[0])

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

	root := ui.Column(c).Fill().Padding(6).Gap(2).Background(pal.panel).Radius(TrayMenuRadius).Border(1, pal.edge).
		Font(sans).TextColor(pal.text).FontSize(13)
	root.Opacity(1 - m.Dim)

	if win.Clicked() && !root.Hovered() && m.Close != nil {
		m.Close()
	}

	root.Children(func() {
		for i, it := range items {
			if it.Divider {
				ui.Box(c).Height(1).Margin(3, 8).Background(pal.cardBorder)
			}
			row := ui.Row(c.Key("tm_"+strconv.Itoa(i)+"_"+it.ID)).Height(34).PaddingX(10).Gap(9).Radius(13).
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
					ui.Text(c, it.Hint).Font(mono).FontSize(10.5).TextColor(pal.muted).SingleLine()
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
