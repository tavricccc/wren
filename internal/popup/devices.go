package popup

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"wingo/internal/usage"
)

// The usage of other devices paired with this PC: linking them in the
// settings, and choosing between them on the dashboard.

// thisPC is the dashboard's device key for the local usage.
const thisPC = "local"

// deviceKeys are the dashboard's choices: all, this PC, each device.
func deviceKeys(devs []usage.Device) []string {
	keys := []string{"", thisPC}
	for _, d := range devs {
		keys = append(keys, d.Key)
	}
	return keys
}

// deviceNames label deviceKeys. The picker tells its choices apart by their
// labels, so a name taken already gets the device's address, or a number.
func deviceNames(devs []usage.Device) []string {
	names := []string{"所有裝置", "這台電腦"}
	for _, d := range devs {
		n := d.Name
		if slices.Contains(names, n) && n != d.Address {
			n += " (" + d.Address + ")"
		}
		for slices.Contains(names, n) {
			n += "′"
		}
		names = append(names, n)
	}
	return names
}

// deviceMessages are the messages of the chosen device, or of all.
func deviceMessages(s *usage.Snapshot, device string) []usage.WindowMessage {
	if device == thisPC || device == "" && len(s.Devices) == 0 {
		return s.Messages
	}
	var out []usage.WindowMessage
	if device == "" {
		out = slices.Clone(s.Messages)
	}
	for _, d := range s.Devices {
		if device == "" || d.Key == device {
			out = append(out, d.Messages...)
		}
	}
	return out
}

func (d *Dashboard) devicePicker(c *ui.Context) {
	if d.Usage == nil || len(d.Usage.Devices) == 0 {
		return
	}
	keys, names := deviceKeys(d.Usage.Devices), deviceNames(d.Usage.Devices)
	cur := names[max(0, slices.Index(keys, d.device))]
	if ui.Select(c.Key("ddevice"), &cur, names).Width(150).Changed() {
		d.device = keys[max(0, slices.Index(names, cur))]
	}
}

// shownDevices are the paired devices in the dashboard's figures.
func (d *Dashboard) shownDevices() []usage.Device {
	if d.Usage == nil || d.device == thisPC {
		return nil
	}
	if d.device == "" {
		return d.Usage.Devices
	}
	i := slices.IndexFunc(d.Usage.Devices, func(v usage.Device) bool { return v.Key == d.device })
	if i < 0 {
		return nil
	}
	return d.Usage.Devices[i : i+1]
}

func (d *Dashboard) costIncomplete() bool {
	return slices.ContainsFunc(d.shownDevices(), func(v usage.Device) bool { return v.CostIncomplete && len(v.Messages) > 0 })
}

// deviceProblems says which devices' usage is missing or old.
func (d *Dashboard) deviceProblems(c *ui.Context) {
	devs := d.shownDevices()
	if len(devs) == 0 {
		return
	}
	var parts []string
	if d.Usage.DevicesErr != "" {
		parts = append(parts, usage.RemoteErrText(d.Usage.DevicesErr))
	}
	for _, v := range devs {
		switch problem := v.Problem(); {
		case problem == "" && v.State == "":
			parts = append(parts, v.Name+"：讀取中…")
		case problem != "" && len(v.Messages) > 0 && !v.At.IsZero():
			parts = append(parts, v.Name+"："+problem+"，顯示 "+v.At.Format("1/2 15:04")+" 的資料")
		case problem != "":
			parts = append(parts, v.Name+"："+problem)
		}
	}
	if len(parts) == 0 {
		return
	}
	ui.Text(c, strings.Join(parts, "　")).FontSize(12).TextColor(d.pal.warn).MaxLines(2)
}

func (p *Popup) devicesSection(c *ui.Context) {
	pal := p.pal
	prefs := p.Host.Prefs
	p.settingsSection(c, "其他裝置", func() {
		p.settingRow(c, "合併其他裝置的用量", func() {
			on := prefs.Devices
			if ui.Switch(c.Key("devSw"), &on).Changed() {
				prefs.Devices = on
				if !on {
					p.set.invite, p.set.deviceRemove = "", ""
					p.Host.PairCancel()
				}
				p.commitAgentData("已更新裝置設定")
			}
		})
		if !prefs.Devices || p.Usage == nil {
			return
		}
		if e := p.Usage.DevicesErr; e != "" {
			ui.Text(c, usage.RemoteErrText(e)).FontSize(11).TextColor(pal.danger)
		}
		for _, d := range p.Usage.Devices {
			p.deviceRow(c, d)
		}
		p.pairForm(c, p.Usage.Pair)
		ui.Text(c, "在另一台的 Wren 開啟「分享這台電腦的用量」並建立邀請，再貼到這裡。若兩台同步同一批對話紀錄，用量會重複計算。").FontSize(11).TextColor(pal.muted)
	})
	p.settingsSection(c, "分享用量", func() { p.shareSettings(c) })
}

func (p *Popup) deviceRow(c *ui.Context, d usage.Device) {
	pal := p.pal
	ui.Row(c.Key("dev_"+d.Key)).Gap(6).Padding(5, 8).Radius(9).Background(pal.chip).AlignItems(ui.Center).Children(func() {
		problem := d.Problem()
		dot := pal.ok
		switch {
		case problem != "":
			dot = pal.warn
		case d.State == "":
			dot = pal.faint // not read yet
		}
		ui.Box(c).Size(6, 6).Radius(3).Background(dot)
		ui.Text(c, d.Name).FontSize(12).FontWeight(500).SingleLine().Tooltip(d.Address).Grow(1).Basis(0).MinWidth(0)
		if problem != "" {
			ui.Text(c, problem).FontSize(11).TextColor(pal.warn).SingleLine()
		}
		if p.set.deviceRemove == d.Key {
			if p.textButton(c, "devKeep", "取消", pal.muted, pal.row) {
				p.set.deviceRemove = ""
			}
			if p.textButton(c, "devDrop", "移除", pal.danger, pal.dangerBg) {
				p.set.deviceRemove = ""
				p.Host.RemoveDevice(d.Key)
			}
			return
		}
		if p.textButton(c, "devDel", "✕", pal.muted, pal.chip) {
			p.set.deviceRemove = d.Key
		}
	})
}

// pairForm links another device: paste its invitation, confirm the address,
// compare the code.
func (p *Popup) pairForm(c *ui.Context, st usage.PairState) {
	pal := p.pal
	actions := func(body func()) {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(body)
	}
	note := func(s string, col ui.Color) {
		ui.Text(c, s).FontSize(11).TextColor(col).Grow(1).Basis(0).MinWidth(0)
	}
	ui.Column(c.Key("pair")).Gap(6).PaddingTop(2).Children(func() {
		switch st.Phase {
		case usage.PairOpening, usage.PairAsking:
			actions(func() {
				note("連線中…", pal.muted)
				if p.textButton(c, "pairStop", "取消", pal.muted, pal.row) {
					p.Host.PairCancel()
				}
			})
		case usage.PairConfirm:
			ui.Text(c, "將連線到 "+st.Target).FontSize(12.5).FontWeight(500).FontFeatures("tnum")
			actions(func() {
				note("請確認這是另一台裝置的位址", pal.muted)
				if p.textButton(c, "pairNo", "取消", pal.muted, pal.row) {
					p.Host.PairCancel()
				}
				if p.textButton(c, "pairYes", "連線", pal.accent, pal.accentBg) {
					p.set.invite = ""
					p.Host.PairConfirm()
				}
			})
		case usage.PairWaiting:
			ui.Text(c, st.Code).FontSize(22).FontWeight(600).FontFeatures("tnum").SingleLine()
			actions(func() {
				note("確認另一台裝置顯示相同代碼，並在那邊核准", pal.muted)
				if p.textButton(c, "pairStop", "取消", pal.muted, pal.row) {
					p.Host.PairCancel()
				}
			})
		default:
			var in ui.Element
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				in = p.inlinePathBox(c, "pairIn", &p.set.invite, "貼上另一台裝置的邀請")
			})
			actions(func() {
				switch st.Phase {
				case usage.PairDone:
					note("已連結", pal.ok)
				case usage.PairFailed:
					note(usage.RemoteErrText(st.Err), pal.danger)
				default:
					ui.Spacer(c)
				}
				link := p.textButton(c, "pairGo", "連結裝置", pal.accent, pal.accentBg)
				if (link || in.Submitted()) && strings.TrimSpace(p.set.invite) != "" {
					p.Host.PairOpen(p.set.invite)
				}
			})
		}
	})
}

func (p *Popup) textButton(c *ui.Context, key, label string, fg, bg ui.Color) bool {
	return ui.Text(c.Key(key), label).FontSize(11.5).FontWeight(500).SingleLine().
		TextColor(fg).Background(bg).Radius(8).Padding(4, 10).Cursor(ui.CursorPointer).Clicked()
}
