package popup

import (
	"slices"
	"strings"
	"time"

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

// liveMessages are the last ten minutes of the chosen device, or of all.
func liveMessages(s *usage.Snapshot, device string, now time.Time) []usage.WindowMessage {
	if device == thisPC {
		return s.Live
	}
	var out []usage.WindowMessage
	if device == "" {
		out = slices.Clone(s.Live)
	}
	for _, d := range s.Devices {
		if device == "" || d.Key == device {
			out = append(out, usage.DevicesLive([]usage.Device{d}, now)...)
		}
	}
	return out
}

// liveTitle names what the live tile counts: devices outside the group
// have no live usage.
func (d *Dashboard) liveTitle() string {
	if slices.ContainsFunc(d.shownDevices(), func(v usage.Device) bool { return !v.Group }) {
		return "部分裝置即時"
	}
	return "即時"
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

// devicesSection is the device group: being in it, its members, and adding
// one, by an invitation made here or pasted from the other device.
func (p *Popup) devicesSection(c *ui.Context) {
	pal := p.pal
	prefs := p.Host.Prefs
	note := func(s string, col ui.Color) { ui.Text(c, s).FontSize(11).TextColor(col) }
	p.settingsSection(c, "裝置群組", func() {
		in := prefs.Devices && prefs.Share
		oneWay := prefs.Devices != prefs.Share // links from before there were groups
		var sh usage.Share
		if p.Usage != nil {
			sh = p.Usage.Share
		}
		join := func() {
			prefs.Devices, prefs.Share = true, true
			p.Host.SetSharing(true)
			p.commitAgentData("已加入裝置群組")
		}
		leave := func() {
			prefs.Devices, prefs.Share = false, false
			p.set.invite, p.set.deviceRemove, p.set.leaving = "", "", false
			p.Host.PairCancel()
			p.Host.LeaveGroup()
			p.commitAgentData("已離開裝置群組")
		}
		p.settingRow(c, "合併所有裝置的用量", func() {
			on := in
			if ui.Switch(c.Key("groupSw"), &on).Disabled(sh.Busy).Changed() {
				switch {
				case on:
					join()
				case p.Usage != nil && len(p.Usage.Devices) > 0:
					p.set.leaving = true // linking again takes both devices
				default:
					leave()
				}
			}
		})
		if p.set.leaving && in {
			ui.Row(c.Key("leaving")).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "離開後要重新配對才能再加入。").FontSize(11).TextColor(pal.warn).Grow(1).Basis(0).MinWidth(0)
				if p.textButton(c, "leaveNo", "取消", pal.muted, pal.row) {
					p.set.leaving = false
				}
				if p.textButton(c, "leaveYes", "離開群組", pal.danger, pal.dangerBg) {
					leave()
				}
			})
		}
		if sh.Err != "" {
			note(sh.Err, pal.danger)
		} else if p.Usage != nil && p.Usage.DevicesErr != "" && (in || oneWay) {
			note(usage.RemoteErrText(p.Usage.DevicesErr), pal.danger)
		}
		if oneWay {
			ui.Row(c.Key("oneway")).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "目前只有單向連結。升級後，彼此都看得到對方的用量。").FontSize(11).TextColor(pal.muted).Grow(1).Basis(0).MinWidth(0)
				if p.textButton(c, "onewayStop", "停用", pal.muted, pal.row) && !sh.Busy {
					leave()
				}
				if p.textButton(c, "onewayUp", "升級為群組", pal.accent, pal.accentBg) && !sh.Busy {
					join()
				}
			})
		}
		if !in && !oneWay {
			note("群組裡每台都看得到所有裝置的逐筆用量：時間、agent、模型、token 和費用。不含對話內容、檔案路徑或帳號。", pal.muted)
			return
		}
		if p.Usage == nil {
			return
		}
		for _, d := range p.Usage.Devices {
			p.deviceRow(c, d)
		}
		if in {
			p.shareSettings(c, sh)
			p.pairForm(c, p.Usage.Pair)
			note("在一台建立邀請，貼到另一台就會雙向加入；任何成員都能邀請新裝置。若兩台同步同一批對話紀錄，用量會重複計算。", pal.muted)
		}
	})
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
			drop := "移除"
			if d.Group {
				drop = "移出群組"
			}
			if p.textButton(c, "devDrop", drop, pal.danger, pal.dangerBg) {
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
