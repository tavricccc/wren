package popup

import "github.com/egoist/mygo/ui"

const (
	sans = "Instrument Sans, GenYo Gothic TW, Segoe UI Variable Text, Microsoft JhengHei UI, system-ui"
	mono = "DM Mono, Cascadia Mono, Consolas, monospace"
)

// palette is the popup's own colors, for dark and light desktops.
type palette struct {
	panel, card, cardBorder, row, rowSel, chip ui.Color
	text, muted, faint                         ui.Color
	track                                      ui.Color
	cpu, ram, gpu, net, disk                   ui.Color
	temp, tempBg, port, portBg                 ui.Color
	danger, dangerBg, dangerSolid              ui.Color
	orphanBg, orphanBorder                     ui.Color
}

func paletteFor(dark, material bool) *palette {
	if dark {
		p := &palette{
			panel:      ui.RGBA(16, 18, 24, 0.55),
			card:       ui.RGBA(255, 255, 255, 0.06),
			cardBorder: ui.RGBA(255, 255, 255, 0.07),
			row:        ui.RGBA(255, 255, 255, 0.08),
			rowSel:     ui.RGBA(255, 255, 255, 0.11),
			chip:       ui.RGBA(255, 255, 255, 0.08),
			text:       ui.RGB(238, 241, 247),
			muted:      ui.RGBA(238, 241, 247, 0.52),
			faint:      ui.RGBA(238, 241, 247, 0.32),
			track:      ui.RGBA(255, 255, 255, 0.10),
			cpu:        ui.Hex("#8fb4ff"), ram: ui.Hex("#d6a8ff"), gpu: ui.Hex("#7fd1a8"),
			net: ui.Hex("#8fd0ff"), disk: ui.Hex("#ffb37a"),
			temp: ui.Hex("#ffb37a"), tempBg: ui.RGBA(255, 170, 90, 0.16),
			port: ui.Hex("#8fd0ff"), portBg: ui.RGBA(120, 200, 255, 0.14),
			danger: ui.Hex("#ff9a9a"), dangerBg: ui.RGBA(255, 90, 90, 0.16), dangerSolid: ui.Hex("#e5484d"),
			orphanBg: ui.RGBA(255, 190, 80, 0.08), orphanBorder: ui.RGBA(255, 190, 80, 0.35),
		}
		if !material {
			p.panel = ui.Hex("#15171e")
		}
		return p
	}
	p := &palette{
		panel:      ui.RGBA(250, 250, 252, 0.62),
		card:       ui.RGBA(255, 255, 255, 0.55),
		cardBorder: ui.RGBA(0, 0, 0, 0.06),
		row:        ui.RGBA(0, 0, 0, 0.05),
		rowSel:     ui.RGBA(0, 0, 0, 0.07),
		chip:       ui.RGBA(0, 0, 0, 0.06),
		text:       ui.RGB(24, 26, 32),
		muted:      ui.RGBA(24, 26, 32, 0.55),
		faint:      ui.RGBA(24, 26, 32, 0.35),
		track:      ui.RGBA(0, 0, 0, 0.08),
		cpu:        ui.Hex("#3b6fe0"), ram: ui.Hex("#9a55d6"), gpu: ui.Hex("#1f9a63"),
		net: ui.Hex("#1a8fcf"), disk: ui.Hex("#d9772b"),
		temp: ui.Hex("#c25e14"), tempBg: ui.RGBA(230, 120, 40, 0.13),
		port: ui.Hex("#1574b3"), portBg: ui.RGBA(30, 140, 220, 0.12),
		danger: ui.Hex("#d23b3b"), dangerBg: ui.RGBA(220, 50, 50, 0.10), dangerSolid: ui.Hex("#e5484d"),
		orphanBg: ui.RGBA(230, 160, 30, 0.10), orphanBorder: ui.RGBA(200, 140, 20, 0.45),
	}
	if !material {
		p.panel = ui.Hex("#f4f5f8")
	}
	return p
}

func rgb(v uint32) ui.Color { return ui.RGB(uint8(v>>16), uint8(v>>8), uint8(v)) }
