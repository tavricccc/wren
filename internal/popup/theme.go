package popup

import "github.com/egoist/mygo/ui"

// Radius of the windows' own corners: they draw them, as Windows 11
// rounds a window's at no more than 8 DIPs.
const Radius = 28

// Pad is the room around a panel inside its window, where the shadow
// falls: left, top, right, bottom, in DIPs.
var Pad = [4]float32{28, 20, 28, 40}

const (
	sansFallback = "Instrument Sans, GenYo Gothic TW, Segoe UI Variable Text, Microsoft JhengHei UI, system-ui"
	mono         = "DM Mono, Cascadia Mono, Consolas, monospace"
)

// sans is the windows' text font: the chosen family, then the defaults.
var sans = sansFallback

// Font is the text font, with its fallbacks.
func Font() string { return sans }

// SetFont makes family the text font; "" restores the default.
func SetFont(family string) {
	sans = sansFallback
	if family != "" {
		sans = family + ", " + sansFallback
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
}

func paletteFor(dark, material bool, accent string) *palette {
	a := accentByID(accent)
	if dark {
		acc := ui.Hex(a.Dark)
		p := &palette{
			panel:      ui.RGBA(16, 18, 24, 0.55),
			edge:       ui.RGBA(255, 255, 255, 0.12),
			card:       ui.RGBA(255, 255, 255, 0.06),
			cardBorder: ui.RGBA(255, 255, 255, 0.07),
			row:        ui.RGBA(255, 255, 255, 0.08),
			rowSel:     ui.RGBA(255, 255, 255, 0.11),
			chip:       ui.RGBA(255, 255, 255, 0.08),
			text:       ui.RGB(238, 241, 247),
			muted:      ui.RGBA(238, 241, 247, 0.52),
			faint:      ui.RGBA(238, 241, 247, 0.32),
			track:      ui.RGBA(255, 255, 255, 0.10),
			accent:     acc, accentBg: acc.Alpha(0.16),
			warn: ui.Hex("#ffc266"), hot: ui.Hex("#ff7a7a"), ok: ui.Hex("#4ade80"),
			danger: ui.Hex("#ff9a9a"), dangerBg: ui.RGBA(255, 90, 90, 0.16), dangerSolid: ui.Hex("#e5484d"),
			code: ui.RGBA(0, 0, 0, 0.22),
		}
		if !material {
			p.panel = ui.Hex("#15171e")
		}
		return p
	}
	acc := ui.Hex(a.Light)
	p := &palette{
		panel:      ui.RGBA(250, 250, 252, 0.62),
		edge:       ui.RGBA(0, 0, 0, 0.14),
		card:       ui.RGBA(255, 255, 255, 0.55),
		cardBorder: ui.RGBA(0, 0, 0, 0.06),
		row:        ui.RGBA(0, 0, 0, 0.05),
		rowSel:     ui.RGBA(0, 0, 0, 0.07),
		chip:       ui.RGBA(0, 0, 0, 0.06),
		text:       ui.RGB(24, 26, 32),
		muted:      ui.RGBA(24, 26, 32, 0.55),
		faint:      ui.RGBA(24, 26, 32, 0.35),
		track:      ui.RGBA(0, 0, 0, 0.08),
		accent:     acc, accentBg: acc.Alpha(0.12),
		warn: ui.Hex("#d98a00"), hot: ui.Hex("#d93636"), ok: ui.Hex("#16a34a"),
		danger: ui.Hex("#d23b3b"), dangerBg: ui.RGBA(220, 50, 50, 0.10), dangerSolid: ui.Hex("#e5484d"),
		code: ui.RGBA(0, 0, 0, 0.05),
	}
	if !material {
		p.panel = ui.Hex("#f4f5f8")
	}
	return p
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
func (p *palette) load(pct float64) ui.Color     { return p.ramp(pct, 60, 85, 97) }
func (p *palette) cpuTemp(c float64) ui.Color    { return p.ramp(c, 65, 80, 89) }
func (p *palette) gpuTemp(c float64) ui.Color    { return p.ramp(c, 70, 85, 95) }
func (p *palette) procLoad(pct float64) ui.Color { return p.ramp(pct, 15, 40, 80) }
func (p *palette) fill(pct float64) ui.Color     { return p.ramp(pct, 80, 90, 97) }
func (p *palette) quotaLeft(rem float64) ui.Color { return p.ramp(100-rem, 60, 82, 92) }

// Look is what the windows share of their drawing: the accent, and
// whether glass under the window draws the panel and its edge.
type Look struct {
	Accent  string
	Glass   bool
	OnTheme func(dark bool) // tells the glass the theme, as it changes
	Dim     float32         // how faded the content is, 0 to 1, as it comes and goes
	dark    int8            // last theme told: 0 none, 1 light, 2 dark
}

// palette for this frame; with glass the panel is clear.
func (l *Look) palette(c *ui.Context) *palette {
	dark := c.Theme().Dark
	p := paletteFor(dark, c.Vibrancy() || l.Glass, l.Accent)
	if l.Glass {
		p.panel, p.edge = ui.Transparent, ui.Transparent
	}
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
