package popup

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"wingo/internal/update"
)

// updateSection shows the version, and finds and installs a newer one.
func (p *Popup) updateSection(c *ui.Context) {
	pal, st, prefs := p.pal, p.Update, p.Host.Prefs
	p.settingsSection(c, "更新", func() {
		p.settingRow(c, "版本 "+p.Host.Version, func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				text, col := "", pal.muted
				switch st.State {
				case update.Checking:
					text = "正在檢查…"
				case update.UpToDate:
					text = "已是最新版本"
				case update.Available:
					text = "有新版本 " + st.Version
				case update.Downloading:
					text = fmt.Sprintf("正在下載 %s：%.0f%%", st.Version, st.Progress*100)
				case update.Installing:
					text = "即將關閉並安裝…"
				case update.Failed:
					text, col = st.Err, pal.danger
				}
				if text != "" {
					ui.Text(c, text).FontFeatures("tnum").FontSize(11.5).TextColor(col).SingleLine()
				}
				if st.Busy() {
					return
				}
				if st.Version == "" {
					if p.textButton(c, "updCheck", "檢查更新", pal.text, pal.chip) {
						p.Host.CheckUpdate()
					}
					return
				}
				if p.textButton(c, "updNotes", "更新內容", pal.text, pal.chip) {
					p.Host.OpenURL(st.Page)
				}
				if p.textButton(c, "updGo", "下載並安裝", pal.accent, pal.accentBg) {
					p.Host.InstallUpdate()
				}
			})
		})
		p.settingRow(c, "自動檢查更新", func() {
			on := !prefs.NoUpdateCheck
			if ui.Switch(c.Key("updSw"), &on).Changed() {
				prefs.NoUpdateCheck = !on
				p.Host.Save()
			}
		})
	})
}
