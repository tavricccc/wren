package popup

import "github.com/egoist/mygo/ui"

// cardRadius is a card's corners: concentric with the popup's panel, whose
// content sits 8 DIPs in.
const cardRadius = 14

// Shell is the frame a window draws for itself: a solid panel rounded at
// Radius, inside Pad (left, top, right, bottom DIPs) of transparent room
// where its shadow falls. Windows 11 rounds a window's own corners at no
// more than 8 DIPs, so the windows are transparent and draw their panel.
type Shell struct {
	Radius float32
	Pad    [4]float32
}

// PadX and PadY are the shadow's room across and down, in whole DIPs.
func (s Shell) PadX() int { return int(s.Pad[0] + s.Pad[2]) }
func (s Shell) PadY() int { return int(s.Pad[1] + s.Pad[3]) }

// The windows' shells.
var (
	PopupShell    = Shell{Radius: 22, Pad: [4]float32{24, 16, 24, 32}}
	LauncherShell = Shell{Radius: 26, Pad: [4]float32{32, 20, 32, 44}}
	TrayMenuShell = Shell{Radius: 16, Pad: [4]float32{20, 14, 20, 26}}
)

// frame lays out a window's shell and returns its panel, to fill. A click
// on the shadow's room is a click outside, which calls close.
func frame(c *ui.Context, s Shell, pal *palette, dim float32, close func()) ui.Element {
	win := c.Root().Background(ui.Transparent).Padding(s.Pad[1], s.Pad[2], s.Pad[3], s.Pad[0])
	panel := ui.Column(c.Key("shell")).Grow(1).Background(pal.panel).Radius(s.Radius).Border(1, pal.edge).
		Shadow(0, 12, 32, 0, pal.shadow).Shadow(0, 1, 3, 0, pal.shadow.Alpha(0.25)).
		Font(sans).TextColor(pal.text)
	panel.Opacity(1 - dim)
	if close != nil && win.Clicked() && !panel.Hovered() {
		close()
	}
	return panel
}

// frameAt is frame with the panel at r inside the shell's pad, for a
// window that keeps the panel's largest size while the panel changes.
func frameAt(c *ui.Context, s Shell, pal *palette, dim float32, close func(), r ui.Rect) ui.Element {
	win := c.Root().Background(ui.Transparent)
	panel := ui.Column(c.Key("shell")).Absolute().Left(s.Pad[0]+r.X).Top(s.Pad[1]+r.Y).Width(r.W).Height(r.H).
		Background(pal.panel).Radius(s.Radius).Border(1, pal.edge).
		Shadow(0, 12, 32, 0, pal.shadow).Shadow(0, 1, 3, 0, pal.shadow.Alpha(0.25)).
		Font(sans).TextColor(pal.text)
	panel.Opacity(1 - dim)
	if close != nil && win.Clicked() && !panel.Hovered() {
		close()
	}
	return panel
}

const (
	sansFallback = "Segoe UI Variable Text, Microsoft JhengHei UI, system-ui"
	monoFallback = "Cascadia Mono, Consolas, monospace"
)

// sans and mono are the windows' text and monospace fonts: chosen family, then fallbacks.
var (
	sans = sansFallback
	mono = monoFallback
)

// Font is the text font, with its fallbacks.
func Font() string { return sans }

// SetFont makes family the text font; "" restores the default.
func SetFont(family string) {
	sans = sansFallback
	if family != "" {
		sans = family + ", " + sansFallback
	}
}

// MonoFont is the monospace font, with its fallbacks.
func MonoFont() string { return mono }

// SetMonoFont makes family the monospace font; "" restores the default.
func SetMonoFont(family string) {
	mono = monoFallback
	if family != "" {
		mono = family + ", " + monoFallback
	}
}

// Accent is one main color, in a dark and a light shade.
type Accent struct {
	ID, Name    string
	Dark, Light string
}

// Accents the user can switch between.
var Accents = []Accent{
	{"ice", "冰藍", "#8fb4ff", "#3b6fe0"},
	{"mint", "薄荷", "#7fd1a8", "#1c8a5a"},
	{"amber", "琥珀", "#ffb86b", "#c0630f"},
	{"rose", "玫瑰", "#f59ab6", "#c23f6a"},
	{"lilac", "薰衣草", "#b9a4ff", "#6a4bd4"},
	{"mono", "純色", "#e6e8ee", "#2a2d35"},
}

func accentByID(id string) Accent {
	for _, a := range Accents {
		if a.ID == id {
			return a
		}
	}
	return Accents[0]
}

// palette is the popup's colors: neutrals, one accent, and red for kills.
type palette struct {
	panel, card, cardBorder, row, rowSel, chip ui.Color
	edge                                       ui.Color // the window's outline
	text, muted, faint                         ui.Color
	track                                      ui.Color
	accent, accentBg                           ui.Color
	warn, hot, ok                              ui.Color // load, heat and healthy/live
	danger, dangerBg, dangerSolid              ui.Color
	code                                       ui.Color
	shadow                                     ui.Color // under the panel
	okBg                                       ui.Color // the live tile's tint
	segOn                                      ui.Color // a segmented control's chosen item
	series                                     []ui.Color
}

// seriesDark and seriesLight are the chart colors, by rank: soft and
// distinct on the dark panel, deeper on the light one.
var (
	seriesDark  = []string{"#a9a9f5", "#8ccff2", "#8be0b4", "#f4d06f", "#f0a6cf", "#f5ab84", "#7fd8d2", "#c5a8f5", "#b8d77a", "#9fb3c8"}
	seriesLight = []string{"#6366e8", "#1f9bd6", "#16a36a", "#c99a0e", "#d4508f", "#e07136", "#0f9e94", "#8b5cf6", "#6c9a1f", "#64748b"}
)

func paletteFor(dark bool, accent string) *palette {
	a := accentByID(accent)
	if dark {
		acc := ui.Hex(a.Dark)
		p := &palette{
			panel:      ui.Hex("#18181b"),
			edge:       ui.RGBA(255, 255, 255, 0.09),
			card:       ui.Hex("#212125"),
			cardBorder: ui.RGBA(255, 255, 255, 0.065),
			row:        ui.RGBA(255, 255, 255, 0.05),
			rowSel:     ui.RGBA(255, 255, 255, 0.09),
			chip:       ui.RGBA(255, 255, 255, 0.07),
			text:       ui.RGB(237, 237, 240),
			muted:      ui.RGBA(237, 237, 240, 0.56),
			faint:      ui.RGBA(237, 237, 240, 0.32),
			track:      ui.RGBA(255, 255, 255, 0.08),
			accent:     acc, accentBg: acc.Alpha(0.16),
			warn: ui.Hex("#ffc266"), hot: ui.Hex("#ff7a7a"), ok: ui.Hex("#6ee7a0"),
			danger: ui.Hex("#ff9a9a"), dangerBg: ui.RGBA(255, 90, 90, 0.16), dangerSolid: ui.Hex("#e5484d"),
			code:   ui.RGBA(0, 0, 0, 0.22),
			shadow: ui.RGBA(0, 0, 0, 0.5),
			okBg:   ui.RGBA(52, 211, 120, 0.10),
			segOn:  ui.RGBA(255, 255, 255, 0.12),
		}
		for _, h := range seriesDark {
			p.series = append(p.series, ui.Hex(h))
		}
		return p
	}
	acc := ui.Hex(a.Light)
	p := &palette{
		panel:      ui.Hex("#f2f2f4"),
		edge:       ui.RGBA(0, 0, 0, 0.10),
		card:       ui.Hex("#ffffff"),
		cardBorder: ui.RGBA(0, 0, 0, 0.07),
		row:        ui.RGBA(0, 0, 0, 0.04),
		rowSel:     ui.RGBA(0, 0, 0, 0.07),
		chip:       ui.RGBA(0, 0, 0, 0.055),
		text:       ui.RGB(24, 24, 28),
		muted:      ui.RGBA(24, 24, 28, 0.58),
		faint:      ui.RGBA(24, 24, 28, 0.38),
		track:      ui.RGBA(0, 0, 0, 0.07),
		accent:     acc, accentBg: acc.Alpha(0.12),
		warn: ui.Hex("#c77700"), hot: ui.Hex("#d63232"), ok: ui.Hex("#15924a"),
		danger: ui.Hex("#d23b3b"), dangerBg: ui.RGBA(220, 50, 50, 0.10), dangerSolid: ui.Hex("#e5484d"),
		code:   ui.RGBA(0, 0, 0, 0.05),
		shadow: ui.RGBA(0, 0, 0, 0.2),
		okBg:   ui.RGBA(22, 163, 74, 0.08),
		segOn:  ui.Hex("#ffffff"),
	}
	for _, h := range seriesLight {
		p.series = append(p.series, ui.Hex(h))
	}
	return p
}

// seriesColor is the chart color of the series ranked i; past the palette, grey.
func (p *palette) seriesColor(i int) ui.Color {
	if i >= 0 && i < len(p.series) {
		return p.series[i]
	}
	return p.faint
}

// ramp is the color of a reading: the accent below calm, easing to amber
// at busy and to red at hot.
func (p *palette) ramp(v, calm, busy, hot float64) ui.Color {
	switch {
	case v <= calm:
		return p.accent
	case v <= busy:
		return p.accent.MixOklab(p.warn, float32((v-calm)/(busy-calm)))
	case v <= hot:
		return p.warn.MixOklab(p.hot, float32((v-busy)/(hot-busy)))
	}
	return p.hot
}

// The thresholds of each reading.
func (p *palette) load(pct float64) ui.Color      { return p.ramp(pct, 60, 85, 97) }
func (p *palette) cpuTemp(c float64) ui.Color     { return p.ramp(c, 65, 80, 89) }
func (p *palette) gpuTemp(c float64) ui.Color     { return p.ramp(c, 70, 85, 95) }
func (p *palette) procLoad(pct float64) ui.Color  { return p.ramp(pct, 15, 40, 80) }
func (p *palette) fill(pct float64) ui.Color      { return p.ramp(pct, 80, 90, 97) }
func (p *palette) quotaLeft(rem float64) ui.Color { return p.ramp(100-rem, 60, 82, 92) }

// Look is what the windows share of their drawing: the accent, and how
// faded the content is as the window comes and goes.
type Look struct {
	Accent string
	// Glass and OnTheme are for the composition glass (cmd/wingo/glass.go),
	// which no window uses now: the shells are solid.
	Glass   bool
	OnTheme func(dark bool)
	Dim     float32 // how faded the content is, 0 to 1, as it comes and goes
	dark    int8    // last theme told: 0 none, 1 light, 2 dark
}

// palette for this frame.
func (l *Look) palette(c *ui.Context) *palette {
	dark := c.Theme().Dark
	p := paletteFor(dark, l.Accent)
	d := int8(1)
	if dark {
		d = 2
	}
	if d != l.dark && l.OnTheme != nil {
		l.dark = d
		l.OnTheme(dark)
	}
	return p
}
