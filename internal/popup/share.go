package popup

import (
	"slices"
	"time"

	"github.com/egoist/mygo/ui"

	"wingo/internal/usage"
)

// shareSettings lets other devices read this PC's usage: an invitation to
// paste there, the codes of those that used one, and who has access.
func (p *Popup) shareSettings(c *ui.Context) {
	pal := p.pal
	prefs := p.Host.Prefs
	var sh usage.Share
	if p.Usage != nil {
		sh = p.Usage.Share
	}
	// on a row with buttons the text takes what they leave
	fill := func(s string, col ui.Color) {
		ui.Text(c, s).FontSize(11).TextColor(col).Grow(1).Basis(0).MinWidth(0)
	}
	note := func(s string, col ui.Color) { ui.Text(c, s).FontSize(11).TextColor(col) }

	on := prefs.Share || sh.On // sharing turned on in Syrtis is on here too
	p.settingRow(c, "分享這台電腦的用量", func() {
		if ui.Switch(c.Key("shareSw"), &on).Disabled(sh.Busy).Changed() {
			prefs.Share = on
			p.set.deviceRemove = ""
			p.Host.SetSharing(on)
			p.commitAgentData("已更新分享設定")
		}
	})
	if sh.Err != "" {
		note(sh.Err, pal.danger)
	} else if on && p.Usage != nil && p.Usage.DevicesErr != "" {
		note(usage.RemoteErrText(p.Usage.DevicesErr), pal.danger)
	}
	switch {
	case !on:
		note("只分享 token、費用、訊息數等總計，以及 agent 和模型名稱；不含對話內容、檔案路徑或帳號。", pal.muted)
		return
	case !sh.On && sh.Busy:
		note("啟動中…", pal.muted)
		return
	case !sh.On:
		if p.textButton(c, "shareRetry", "重試", pal.accent, pal.accentBg) {
			p.Host.SetSharing(true)
		}
		return
	case !sh.Approved:
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			fill("掃描範圍變了，分享已暫停。重新允許後，其他裝置要重新連結。", pal.warn)
			if p.textButton(c, "shareAllow", "重新允許", pal.accent, pal.accentBg) && !sh.Busy {
				p.Host.SetSharing(true)
			}
		})
		return
	}

	p.settingRow(c, "連線位址", func() {
		ips, names := shareAddressNames(sh)
		cur := names[slices.Index(ips, sh.Host)]
		if ui.Select(c.Key("shareAddr"), &cur, names).Width(230).Changed() && !sh.Busy {
			p.Host.SetShareAddress(ips[max(0, slices.Index(names, cur))])
		}
	})
	if !sh.Listening {
		note("目前無法在這個位址接受連線，請改選其他位址。", pal.warn)
	} else if slices.ContainsFunc(sh.Addresses, func(a usage.ShareAddress) bool { return a.IP == sh.Host && a.Public }) {
		note("這個位址可能可以從網際網路連到。", pal.warn)
	}

	for _, r := range sh.Requests {
		ui.Column(c.Key("req_"+r.ID)).Gap(4).Padding(8, 10).Radius(9).Background(pal.chip).Children(func() {
			ui.Text(c, r.Code).FontSize(22).FontWeight(600).FontFeatures("tnum").SingleLine()
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				fill("另一台裝置顯示相同代碼才核准", pal.muted)
				if p.textButton(c, "reqNo", "拒絕", pal.muted, pal.row) && !sh.Busy {
					p.Host.AnswerRequest(r.ID, false)
				}
				if p.textButton(c, "reqYes", "核准", pal.accent, pal.accentBg) && !sh.Busy {
					p.Host.AnswerRequest(r.ID, true)
				}
			})
		})
	}
	for _, g := range sh.Grants {
		p.grantRow(c, g, sh.Busy)
	}

	ui.Row(c.Key("invite")).Gap(6).AlignItems(ui.Center).Children(func() {
		if sh.Invite.URL == "" {
			fill("Windows 詢問防火牆時請選「允許」", pal.muted)
			if p.textButton(c, "invNew", "建立邀請", pal.accent, pal.accentBg) && !sh.Busy && sh.Listening {
				p.Host.CreateInvite()
			}
			return
		}
		fill("邀請已複製，請在 "+time.UnixMilli(sh.Invite.ExpiresAt).Format("15:04")+" 前貼到另一台的 Wren", pal.ok)
		if p.textButton(c, "invDrop", "取消", pal.muted, pal.row) && !sh.Busy {
			p.Host.CancelInvite()
		}
		if p.textButton(c, "invCopy", "再次複製", pal.accent, pal.accentBg) {
			p.Host.CopyInvite(sh.Invite.URL)
		}
	})
}

// shareAddressNames are the addresses to choose from and their labels, the
// one in use among them even when the PC no longer has it.
func shareAddressNames(sh usage.Share) (ips, names []string) {
	for _, a := range sh.Addresses {
		ips = append(ips, a.IP)
		names = append(names, a.IP+" · "+a.Adapter)
	}
	if !slices.Contains(ips, sh.Host) {
		label := sh.Host
		switch label {
		case "":
			label = "尚未選擇"
		case "127.0.0.1":
			label += " · 僅限本機"
		}
		ips, names = append(ips, sh.Host), append(names, label)
	}
	return ips, names
}

// grantRow is a device with access. It has told no name, only its key.
func (p *Popup) grantRow(c *ui.Context, g usage.ShareGrant, busy bool) {
	pal := p.pal
	ui.Row(c.Key("grant_"+g.ID)).Gap(6).Padding(5, 8).Radius(9).Background(pal.chip).AlignItems(ui.Center).Children(func() {
		ui.Box(c).Size(6, 6).Radius(3).Background(pal.ok)
		ui.Text(c, "已授權裝置 "+g.Fingerprint[:min(8, len(g.Fingerprint))]).FontSize(12).FontWeight(500).SingleLine().Grow(1).Basis(0).MinWidth(0)
		ui.Text(c, time.UnixMilli(g.CreatedAt).Format("2006/1/2 15:04")).FontSize(11).TextColor(pal.muted).FontFeatures("tnum").SingleLine()
		if p.set.deviceRemove == g.ID {
			if p.textButton(c, "grantKeep", "取消", pal.muted, pal.row) {
				p.set.deviceRemove = ""
			}
			if p.textButton(c, "grantDrop", "撤銷", pal.danger, pal.dangerBg) && !busy {
				p.set.deviceRemove = ""
				p.Host.RevokeGrant(g.ID)
			}
			return
		}
		if p.textButton(c, "grantDel", "✕", pal.muted, pal.chip) {
			p.set.deviceRemove = g.ID
		}
	})
}
