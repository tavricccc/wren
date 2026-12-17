package popup

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"wingo/internal/settings"
	"wingo/internal/usage"
)

// SettingsHost connects the in-popup Settings page to application services.
type SettingsHost struct {
	Prefs             *settings.Settings
	Save              func()
	SetTheme          func(theme string)
	SetAccent         func(accent string)
	SetFont           func(font string)
	SetMonoFont       func(font string)
	SetNetBits        func(bits bool)
	OpenAtLogin       func() bool
	SetOpenAtLogin    func(on bool) error
	SetNoHotkey       func(off bool)
	TrySetHotkey      func(acc string) error
	UnregisterHotkey  func()
	RegisterHotkey    func()
	SetNoWinKey       func(off bool)
	SetLauncher       func(on bool)
	PickFolder        func(title, initial string, done func(path string))
	ApplyAgentData    func()
	ValidateClaudeDir func(candidate string, existing []string, done func(reason string))

	// Linking other devices; the progress comes back in the usage snapshot.
	PairOpen     func(invite string)
	PairConfirm  func()
	PairCancel   func()
	RemoveDevice func(key string)

	// Sharing this PC's usage with them.
	SetSharing      func(on bool)
	LeaveGroup      func() // also stops sharing
	SetShareAddress func(ip string)
	CreateInvite    func() // it is copied once made
	CopyInvite      func(url string)
	CancelInvite    func()
	AnswerRequest   func(id string, approve bool)
	RevokeGrant     func(id string)
}

type settingsState struct {
	fonts      []string
	monoFonts  []string
	recording  bool
	keyErr     string
	dirDrafts  map[string]string
	dirEditing map[string]bool

	extraClient string
	extraPath   string
	extraErr    string

	claudeDraft      string
	claudeErr        string
	claudeValidating bool

	invite       string // of a device to link
	deviceRemove string // the device or access whose removal is to be confirmed
	leaving      bool   // leaving the group is to be confirmed

	statusMsg string
	statusAt  time.Time
}

const defaultFontLabel = "預設"

// CollectFontChoices enumerates available proportional and monospace font
// families for the settings pickers. Safe to call off the main thread.
func CollectFontChoices() (sansList, monoList []string) {
	sansList = []string{defaultFontLabel}
	monoList = []string{defaultFontLabel}
	for _, f := range ui.FontFamilies() {
		isMono := f.Monospaced || strings.Contains(strings.ToLower(f.Name), "mono")
		if isMono {
			monoList = append(monoList, f.Name)
		} else {
			sansList = append(sansList, f.Name)
		}
	}
	return sansList, monoList
}

func (p *Popup) initSettingsState() {
	if p.set.dirDrafts == nil {
		p.set.dirDrafts = map[string]string{}
	}
	if p.set.dirEditing == nil {
		p.set.dirEditing = map[string]bool{}
	}
	if p.set.extraClient == "" {
		p.set.extraClient = "claude"
	}
}

// OpenSettings slides the popup to the in-popup settings page.
func (p *Popup) OpenSettings() {
	p.initSettingsState()
	p.syncDirDrafts()
	p.inSettings = true
	p.hasSel = false
}

// CloseSettings returns from settings to the active tab.
func (p *Popup) CloseSettings() {
	if p.set.recording {
		p.stopRecordingHotkey()
	}
	p.inSettings = false
}

// InSettings reports whether the settings page is currently open.
func (p *Popup) InSettings() bool { return p.inSettings }

func (p *Popup) syncDirDrafts() {
	if p.Host == nil || p.Host.Prefs == nil {
		return
	}
	p.initSettingsState()
	for _, spec := range usage.AgentDirSpecs {
		if spec.ReadOnly {
			continue
		}
		if p.Host.Prefs.AgentDirs != nil {
			p.set.dirDrafts[spec.ID] = p.Host.Prefs.AgentDirs[spec.ID]
		} else {
			p.set.dirDrafts[spec.ID] = ""
		}
	}
}

func (p *Popup) settingsNotice(msg string) {
	p.set.statusMsg = msg
	p.set.statusAt = time.Now()
}

func (p *Popup) settingsPage(c *ui.Context) {
	pal := p.pal
	if p.Host == nil || p.Host.Prefs == nil {
		ui.Text(c, "設定尚未就緒").TextColor(pal.muted).Padding(16)
		return
	}
	p.initSettingsState()
	prefs := p.Host.Prefs
	dark := c.Theme().Dark

	// Header bar: back button + title + transient status badge
	ui.Row(c).Gap(8).Padding(4, 6).Radius(cardRadius).Background(pal.card).Border(1, pal.cardBorder).AlignItems(ui.Center).Children(func() {
		back := ui.Row(c.Key("setBack")).Gap(4).Padding(5, 10, 5, 7).Radius(99).AlignItems(ui.Center).Cursor(ui.CursorPointer)
		if back.Hovered() {
			back.Background(pal.row)
		}
		back.Children(func() {
			ui.Icon(c, svgBack).Size(14, 14).TextColor(pal.text)
			ui.Text(c, "返回").FontSize(12.5).FontWeight(500)
		})
		if back.Clicked() {
			p.CloseSettings()
		}
		ui.Spacer(c)
		ui.Text(c, "設定").FontSize(13).FontWeight(600)
		ui.Spacer(c)
		if p.set.statusMsg != "" && time.Since(p.set.statusAt) < 3*time.Second {
			ui.Text(c, p.set.statusMsg).FontSize(11).TextColor(pal.accent).PaddingRight(8).SingleLine()
			c.After(3 * time.Second)
		} else {
			ui.Box(c).Width(54) // balance back button width for optical center
		}
	})

	ui.Scroll(c.Key("settingsScroll")).Grow(1).Basis(0).MinHeight(0).MarginX(-8).PaddingX(8).ScrollbarInsets(0, 2).Gap(8).Children(func() {
		// Card 1: 外觀與顯示
		p.settingsSection(c, "外觀與顯示", func() {
			p.settingRow(c, "外觀", func() {
				themes := []string{"", "light", "dark"}
				labels := []string{"系統", "淺色", "深色"}
				sel := max(0, slices.Index(themes, prefs.Theme))
				if p.pillSegment(c, "theme", labels, &sel) {
					prefs.Theme = themes[sel]
					if p.Host.SetTheme != nil {
						p.Host.SetTheme(prefs.Theme)
					}
					p.Host.Save()
				}
			})

			p.settingRow(c, "主色", func() {
				ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
					for _, ac := range Accents {
						col := ui.Hex(ac.Light)
						if dark {
							col = ui.Hex(ac.Dark)
						}
						dot := ui.Box(c.Key("ac"+ac.ID)).Size(20, 20).Radius(10).Background(col).Cursor(ui.CursorPointer).Tooltip(ac.Name)
						if ac.ID == prefs.Accent {
							dot.Border(2, pal.text)
						}
						if dot.Clicked() {
							prefs.Accent = ac.ID
							p.Accent = ac.ID
							if p.Host.SetAccent != nil {
								p.Host.SetAccent(ac.ID)
							}
							p.Host.Save()
						}
					}
				})
			})

			p.settingRow(c, "字體", func() {
				if p.set.fonts == nil {
					p.set.fonts, p.set.monoFonts = CollectFontChoices()
				}
				cur := prefs.Font
				if cur == "" {
					cur = defaultFontLabel
				}
				if ui.Select(c.Key("fontSel"), &cur, p.set.fonts).Width(178).Changed() {
					if cur == defaultFontLabel {
						cur = ""
					}
					prefs.Font = cur
					SetFont(cur)
					if p.Host.SetFont != nil {
						p.Host.SetFont(cur)
					}
					p.Host.Save()
				}
			})

			p.settingRow(c, "網路單位", func() {
				sel := 0
				if prefs.NetBits {
					sel = 1
				}
				if p.pillSegment(c, "netunit", []string{"MB/s", "Mb/s"}, &sel) {
					prefs.NetBits = sel == 1
					NetBits = prefs.NetBits
					if p.Host.SetNetBits != nil {
						p.Host.SetNetBits(prefs.NetBits)
					}
					p.Host.Save()
				}
			})

			p.settingRow(c, "額度條", func() {
				sel := 0
				if prefs.QuotaUsed {
					sel = 1
				}
				if p.pillSegment(c, "qdir", []string{"剩餘", "已用"}, &sel) {
					prefs.QuotaUsed = sel == 1
					p.Host.Save()
				}
			})

			p.settingRow(c, "額度配速", func() {
				modes := []string{"historical", "linear", "off"}
				labels := []string{"歷史", "線性", "關閉"}
				sel := max(0, slices.Index(modes, prefs.PaceMode))
				if p.pillSegment(c, "pace", labels, &sel) {
					prefs.PaceMode = modes[sel]
					p.Host.Save()
				}
			})
		})

		// Card 2: 系統與啟動器
		p.settingsSection(c, "系統與啟動器", func() {
			p.settingRow(c, "開機時啟動", func() {
				on := p.Host.OpenAtLogin != nil && p.Host.OpenAtLogin()
				if ui.Switch(c.Key("loginSw"), &on).Changed() && p.Host.SetOpenAtLogin != nil {
					_ = p.Host.SetOpenAtLogin(on)
				}
			})

			p.settingRow(c, "啟動器", func() {
				on := !prefs.NoLauncher
				if ui.Switch(c.Key("launchSw"), &on).Changed() {
					prefs.NoLauncher = !on
					if p.Host.SetLauncher != nil {
						p.Host.SetLauncher(on)
					}
					p.Host.Save()
				}
			})
			if prefs.NoLauncher {
				return
			}

			p.settingRow(c, "啟動器快捷鍵", func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					if !prefs.NoHotkey {
						p.hotkeyField(c)
					}
					on := !prefs.NoHotkey
					if ui.Switch(c.Key("hkSw"), &on).Disabled(on && prefs.NoWinKey).Changed() {
						prefs.NoHotkey = !on
						if p.Host.SetNoHotkey != nil {
							p.Host.SetNoHotkey(prefs.NoHotkey)
						}
						p.Host.Save()
					}
				})
			})

			p.settingRow(c, "Win 鍵開啟啟動器", func() {
				on := !prefs.NoWinKey
				if ui.Switch(c.Key("winSw"), &on).Disabled(on && prefs.NoHotkey).Changed() {
					prefs.NoWinKey = !on
					if p.Host.SetNoWinKey != nil {
						p.Host.SetNoWinKey(prefs.NoWinKey)
					}
					p.Host.Save()
				}
			})

			if p.set.keyErr != "" {
				ui.Text(c, p.set.keyErr).FontSize(11).TextColor(pal.danger)
			}
		})

		// Card 3: Agent data — per-agent directories
		p.settingsSection(c, "Agent 資料來源", func() {
			ui.Text(c, "各 Agent 紀錄檔目錄（留空使用預設路徑；變更會即時套用並重掃）").FontSize(11).TextColor(pal.muted)
			dataCfg := p.currentDataConfig()
			for _, spec := range usage.AgentDirSpecs {
				p.agentDirRow(c, spec, dataCfg)
			}
		})

		// Card: quota sources beyond the defaults
		p.settingsSection(c, "額度來源", func() {
			p.settingRow(c, "Cursor", func() {
				on := prefs.CursorQuota
				if ui.Switch(c.Key("curQSw"), &on).Changed() {
					prefs.CursorQuota = on
					p.commitAgentData("已更新額度設定")
				}
			})
			p.settingRow(c, "Antigravity：讀取執行中的 IDE", func() {
				on := prefs.AntigravityIDE
				if ui.Switch(c.Key("agIdeSw"), &on).Changed() {
					prefs.AntigravityIDE = on
					p.commitAgentData("已更新額度設定")
				}
			})
			p.settingRow(c, "Antigravity：OAuth 直連 Google", func() {
				on := prefs.AntigravityRemote
				if ui.Switch(c.Key("agRemSw"), &on).Changed() {
					prefs.AntigravityRemote = on
					p.commitAgentData("已更新額度設定")
				}
			})
			ui.Text(c, "Antigravity 預設只用 agy CLI 查詢；另外兩條路線使用內部介面，Google 條款寫明可能導致帳號停權。").FontSize(11).TextColor(pal.muted)
		})

		p.devicesSection(c)

		// Card 4: Extra scan directories (TOKSCALE_EXTRA_DIRS)
		p.settingsSection(c, "額外掃描目錄", func() {
			ui.Text(c, "透過 TOKSCALE_EXTRA_DIRS 加入其他目錄（例如 WSL 中的 .claude\\projects）").FontSize(11).TextColor(pal.muted)
			for i, ed := range prefs.ExtraDirs {
				p.extraDirItemRow(c, i, ed)
			}
			// Inline add form
			ui.Column(c).Gap(6).PaddingTop(2).Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Select(c.Key("extraClient"), &p.set.extraClient, usage.ExtraDirClients).Width(116)
					p.inlinePathBox(c, "extraPathIn", &p.set.extraPath, `例如 \\wsl.localhost\Ubuntu\...`)
					p.folderBtn(c, "extraPick", "選擇額外掃描目錄", p.set.extraPath, func(dir string) {
						p.set.extraPath = dir
					})
				})
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					if p.set.extraErr != "" {
						ui.Text(c, p.set.extraErr).FontSize(11).TextColor(pal.danger).Grow(1).MinWidth(0)
					} else {
						ui.Spacer(c)
					}
					add := ui.Text(c.Key("extraAdd"), "新增目錄").FontSize(11.5).FontWeight(500).
						TextColor(pal.accent).Background(pal.accentBg).Radius(8).Padding(4, 10).Cursor(ui.CursorPointer)
					if add.Clicked() {
						path := strings.TrimSpace(p.set.extraPath)
						if path == "" {
							p.set.extraErr = "請輸入目錄路徑"
						} else {
							prefs.ExtraDirs = append(prefs.ExtraDirs, settings.ExtraDir{Client: p.set.extraClient, Path: path})
							p.set.extraPath, p.set.extraErr = "", ""
							p.commitAgentData("已新增並重掃")
						}
					}
				})
			})
		})

		// Card 5: Extra Claude accounts (CLAUDE_CONFIG_DIR)
		p.settingsSection(c, "額外 Claude 帳號", func() {
			ui.Text(c, "CLAUDE_CONFIG_DIR 目錄，每個帳號各自顯示一張額度卡與掃描紀錄").FontSize(11).TextColor(pal.muted)
			for i, dir := range prefs.ClaudeConfigDirs {
				p.claudeDirItemRow(c, i, dir)
			}
			ui.Column(c).Gap(6).PaddingTop(2).Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					p.inlinePathBox(c, "claudeDirIn", &p.set.claudeDraft, `例如 C:\Users\...\claude-work`)
					p.folderBtn(c, "claudePick", "選擇 Claude 設定目錄", p.set.claudeDraft, func(dir string) {
						p.set.claudeDraft = dir
						p.set.claudeErr = ""
					})
				})
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					if p.set.claudeErr != "" {
						ui.Text(c, p.set.claudeErr).FontSize(11).TextColor(pal.danger).Grow(1).MinWidth(0)
					} else if p.set.claudeValidating {
						ui.Text(c, "驗證目錄中…").FontSize(11).TextColor(pal.muted).Grow(1)
					} else {
						ui.Spacer(c)
					}
					label := "驗證並新增"
					if p.set.claudeValidating {
						label = "驗證中…"
					}
					btn := ui.Text(c.Key("claudeAdd"), label).FontSize(11.5).FontWeight(500).
						TextColor(pal.accent).Background(pal.accentBg).Radius(8).Padding(4, 10).Cursor(ui.CursorPointer)
					if btn.Clicked() && !p.set.claudeValidating {
						cand := strings.TrimSpace(p.set.claudeDraft)
						if cand == "" {
							p.set.claudeErr = "請輸入目錄路徑"
						} else if p.Host.ValidateClaudeDir != nil {
							p.set.claudeValidating = true
							p.set.claudeErr = ""
							existing := slices.Clone(prefs.ClaudeConfigDirs)
							p.Host.ValidateClaudeDir(cand, existing, func(reason string) {
								p.set.claudeValidating = false
								if reason != "" {
									p.set.claudeErr = usage.ClaudeDirReasonText(reason)
									return
								}
								prefs.ClaudeConfigDirs = append(prefs.ClaudeConfigDirs, cand)
								p.set.claudeDraft = ""
								p.set.claudeErr = ""
								p.commitAgentData("已新增帳號")
							})
						}
					}
				})
			})
		})
	})
}

func (p *Popup) settingsSection(c *ui.Context, title string, body func()) {
	pal := p.pal
	ui.Column(c.Key("sec_"+title)).Gap(8).Padding(12, 14).Radius(cardRadius).Background(pal.card).Border(1, pal.cardBorder).Children(func() {
		p.label(c, title)
		body()
	})
}

func (p *Popup) settingRow(c *ui.Context, label string, control func()) {
	ui.Row(c.Key("sr_" + label)).AlignItems(ui.Center).Gap(10).MinHeight(32).Children(func() {
		ui.Text(c, label).FontSize(12.5).Grow(1).MinWidth(0)
		control()
	})
}

func (p *Popup) pillSegment(c *ui.Context, id string, labels []string, selected *int) bool {
	pal := p.pal
	i := segControl(c, "seg_"+id, pal, segStyle{H: 30, Pad: 3, Gap: 1, Radius: 10, PadX: 10}, len(labels), *selected,
		func(i int, active, hov bool) { segText(c, pal, labels[i], 12, active, hov) })
	if i < 0 {
		return false
	}
	*selected = i
	return true
}

func (p *Popup) agentDirRow(c *ui.Context, spec usage.AgentDirSpec, cfg usage.DataConfig) {
	pal := p.pal
	prefs := p.Host.Prefs
	effPath, overridden := usage.EffectiveAgentDir(spec, cfg)
	exists := usage.DirExists(effPath)

	ui.Column(c.Key("adir_"+spec.ID)).Gap(4).Padding(6, 8).Radius(12).Background(pal.chip.Alpha(0.55)).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			dotCol := pal.faint
			if exists {
				dotCol = ui.Hex("#4ade80")
			}
			ui.Box(c).Size(6, 6).Radius(3).Background(dotCol)
			ui.Text(c, spec.Label).FontSize(12).FontWeight(500).SingleLine()
			if spec.EnvVar != "" {
				ui.Text(c, spec.EnvVar).FontFeatures("tnum").FontSize(10).TextColor(pal.faint).SingleLine()
			}
			ui.Spacer(c)
			if overridden {
				rst := ui.Row(c.Key("rst_"+spec.ID)).Padding(2, 5).Radius(6).Cursor(ui.CursorPointer).Tooltip("還原預設路徑")
				if rst.Hovered() {
					rst.Background(pal.row)
				}
				rst.Children(func() {
					ui.Icon(c, svgReset).Size(12, 12).TextColor(pal.muted)
				})
				if rst.Clicked() {
					if prefs.AgentDirs != nil {
						delete(prefs.AgentDirs, spec.ID)
					}
					p.set.dirDrafts[spec.ID] = ""
					p.commitAgentData("已還原預設")
				}
			}
		})

		if spec.ReadOnly {
			ui.Text(c, effPath).FontFeatures("tnum").FontSize(10.5).TextColor(pal.muted).SingleLine().TruncateMiddle()
			return
		}

		draft := p.set.dirDrafts[spec.ID]
		ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
			box := ui.Row(c).Grow(1).Basis(0).MinWidth(0).Padding(4, 8).Radius(8).Background(pal.code).Border(1, pal.cardBorder)
			var in ui.Element
			box.Children(func() {
				in = ui.TextInputBase(c.Key("di_"+spec.ID), &draft).Grow(1).FontFeatures("tnum").FontSize(11).
					Placeholder(effPath).PlaceholderColor(pal.faint)
			})
			p.set.dirDrafts[spec.ID] = draft
			if in.Submitted() || in.FocusLeft() {
				cur := ""
				if prefs.AgentDirs != nil {
					cur = prefs.AgentDirs[spec.ID]
				}
				trimmed := strings.TrimSpace(draft)
				if trimmed != cur {
					p.setAgentDirOverride(spec.ID, trimmed)
				}
			}
			p.folderBtn(c, "dp_"+spec.ID, "選擇 "+spec.Label+" 目錄", effPath, func(dir string) {
				p.set.dirDrafts[spec.ID] = dir
				p.setAgentDirOverride(spec.ID, dir)
			})
		})
	})
}

func (p *Popup) setAgentDirOverride(id, dir string) {
	prefs := p.Host.Prefs
	if prefs.AgentDirs == nil {
		prefs.AgentDirs = map[string]string{}
	}
	if dir == "" {
		delete(prefs.AgentDirs, id)
	} else {
		prefs.AgentDirs[id] = dir
	}
	p.commitAgentData("已套用並重掃")
}

func (p *Popup) extraDirItemRow(c *ui.Context, idx int, ed settings.ExtraDir) {
	pal := p.pal
	prefs := p.Host.Prefs
	ui.Row(c.Key("ed_"+strconv.Itoa(idx))).Gap(6).Padding(5, 8).Radius(9).Background(pal.chip).AlignItems(ui.Center).Children(func() {
		ui.Text(c, ed.Client).FontFeatures("tnum").FontSize(10.5).TextColor(pal.accent).Background(pal.accentBg).Radius(5).Padding(1, 5).SingleLine()
		ui.Text(c, ed.Path).FontFeatures("tnum").FontSize(11).TextColor(pal.text).SingleLine().TruncateMiddle().Grow(1).Basis(0).MinWidth(0)
		del := ui.Text(c.Key("edel_"+strconv.Itoa(idx)), "✕").FontSize(11).TextColor(pal.muted).Padding(1, 5).Radius(5).Cursor(ui.CursorPointer)
		if del.Hovered() {
			del.Background(pal.dangerBg).TextColor(pal.danger)
		}
		if del.Clicked() {
			prefs.ExtraDirs = slices.Delete(prefs.ExtraDirs, idx, idx+1)
			p.commitAgentData("已移除並重掃")
		}
	})
}

func (p *Popup) claudeDirItemRow(c *ui.Context, idx int, dir string) {
	pal := p.pal
	prefs := p.Host.Prefs
	ui.Row(c.Key("cd_"+strconv.Itoa(idx))).Gap(6).Padding(5, 8).Radius(9).Background(pal.chip).AlignItems(ui.Center).Children(func() {
		dotCol := pal.faint
		if usage.DirExists(dir) {
			dotCol = ui.Hex("#4ade80")
		}
		ui.Box(c).Size(6, 6).Radius(3).Background(dotCol)
		ui.Text(c, dir).FontFeatures("tnum").FontSize(11).TextColor(pal.text).SingleLine().TruncateMiddle().Grow(1).Basis(0).MinWidth(0)
		del := ui.Text(c.Key("cdel_"+strconv.Itoa(idx)), "✕").FontSize(11).TextColor(pal.muted).Padding(1, 5).Radius(5).Cursor(ui.CursorPointer)
		if del.Hovered() {
			del.Background(pal.dangerBg).TextColor(pal.danger)
		}
		if del.Clicked() {
			prefs.ClaudeConfigDirs = slices.Delete(prefs.ClaudeConfigDirs, idx, idx+1)
			p.commitAgentData("已移除帳號")
		}
	})
}

func (p *Popup) inlinePathBox(c *ui.Context, key string, val *string, placeholder string) ui.Element {
	pal := p.pal
	var in ui.Element
	ui.Row(c).Grow(1).Basis(0).MinWidth(0).Padding(5, 8).Radius(8).Background(pal.code).Border(1, pal.cardBorder).Children(func() {
		in = ui.TextInputBase(c.Key(key), val).Grow(1).FontFeatures("tnum").FontSize(11).
			Placeholder(placeholder).PlaceholderColor(pal.faint)
	})
	return in
}

func (p *Popup) folderBtn(c *ui.Context, key, title, initial string, onPick func(string)) {
	pal := p.pal
	btn := ui.Box(c.Key(key)).Size(26, 26).Radius(7).Background(pal.chip).Center().Cursor(ui.CursorPointer).Tooltip("瀏覽資料夾")
	if btn.Hovered() {
		btn.Background(pal.rowSel)
	}
	btn.Children(func() {
		ui.Icon(c, svgFolder).Size(13, 13).TextColor(pal.muted)
	})
	if btn.Clicked() && p.Host != nil && p.Host.PickFolder != nil {
		p.Host.PickFolder(title, initial, onPick)
	}
}

func (p *Popup) commitAgentData(msg string) {
	if p.Host == nil {
		return
	}
	p.Host.Save()
	if p.Host.ApplyAgentData != nil {
		p.Host.ApplyAgentData()
	}
	p.settingsNotice(msg)
}

func (p *Popup) currentDataConfig() usage.DataConfig {
	if p.Host == nil || p.Host.Prefs == nil {
		return usage.DataConfig{}
	}
	pr := p.Host.Prefs
	extra := make([]usage.ExtraDir, len(pr.ExtraDirs))
	for i, e := range pr.ExtraDirs {
		extra[i] = usage.ExtraDir{Client: e.Client, Path: e.Path}
	}
	return usage.DataConfig{
		AgentDirs:         pr.AgentDirs,
		ExtraDirs:         extra,
		ClaudeConfigDir:   pr.ClaudeConfigDirs,
		AntigravityRemote: pr.AntigravityRemote,
		AntigravityIDE:    pr.AntigravityIDE,
		CursorQuota:       pr.CursorQuota,
	}
}

func (p *Popup) hotkeyField(c *ui.Context) {
	pal := p.pal
	prefs := p.Host.Prefs
	f := ui.Box(c.Key("hotkey")).Focusable().MinWidth(116).Padding(4, 10).Radius(8).
		Border(1, pal.cardBorder).Background(pal.chip).Cursor(ui.CursorPointer).Center()
	if p.set.recording && !f.Focused() {
		p.stopRecordingHotkey()
	}
	label := strings.ReplaceAll(prefs.Hotkey, "+", " + ")
	if p.set.recording {
		label = "按下組合鍵…"
		f.Border(1, pal.accent)
		if acc, ok := hotkeyCombo(c); ok {
			if p.Host.TrySetHotkey != nil {
				if err := p.Host.TrySetHotkey(acc); err != nil {
					p.set.keyErr = acc + " 無法使用：" + err.Error()
				} else {
					prefs.Hotkey = acc
					p.Host.Save()
					p.set.keyErr = ""
				}
			}
			p.stopRecordingHotkey()
		} else if c.KeyDown(ui.KeyEscape) {
			p.stopRecordingHotkey()
		}
	}
	rec := p.set.recording
	f.Children(func() {
		t := ui.Text(c, label).FontFeatures("tnum").FontSize(11.5)
		if rec {
			t.TextColor(pal.accent)
		}
	})
	if f.Clicked() && !p.set.recording {
		f.Focus()
		if p.Host.UnregisterHotkey != nil {
			p.Host.UnregisterHotkey()
		}
		p.set.recording, p.set.keyErr = true, ""
	}
}

func (p *Popup) stopRecordingHotkey() {
	p.set.recording = false
	if p.Host != nil && p.Host.RegisterHotkey != nil {
		p.Host.RegisterHotkey()
	}
}

func hotkeyCombo(c *ui.Context) (string, bool) {
	m := c.Modifiers()
	if m == 0 {
		return "", false
	}
	for _, k := range c.KeysDown() {
		name := hotkeyName(k)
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
			return "", false
		}
		return strings.Join(append(parts, name), "+"), true
	}
	return "", false
}

func hotkeyName(k ui.Key) string {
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
