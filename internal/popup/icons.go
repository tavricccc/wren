package popup

import (
	"embed"
	"strings"

	"github.com/egoist/mygo/ui"

	"wingo/internal/usage"
)

//go:embed agenticons/*
var agentIconFS embed.FS

// Crisp 16x16 / 24x24 Lucide-style vector UI icons.
var (
	svgGear = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 1 1-4 0v-.09a1.65 1.65 0 0 0-1-1.51 1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 1 1 0-4h.09a1.65 1.65 0 0 0 1.51-1 1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33h.08a1.65 1.65 0 0 0 1-1.51V3a2 2 0 1 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82v.08a1.65 1.65 0 0 0 1.51 1H21a2 2 0 1 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z"/></svg>`))

	svgBack = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M15 18l-6-6 6-6"/></svg>`))

	svgRefresh = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M21 12a9 9 0 1 1-2.64-6.36"/><path d="M21 3v6h-6"/></svg>`))

	svgFolder = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/></svg>`))

	svgReset = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M3 12a9 9 0 1 0 3-6.7L3 8"/><path d="M3 3v5h5"/></svg>`))

	svgMonitor = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="4" width="18" height="12" rx="2"/><path d="M8 20h8"/><path d="M12 16v4"/></svg>`))

	svgSearch = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="11" cy="11" r="7"/><path d="m20 20-3.5-3.5"/></svg>`))

	svgPower = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 3v9"/><path d="M18.36 6.64a9 9 0 1 1-12.73 0"/></svg>`))

	svgBars = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M6 20v-6"/><path d="M12 20V6"/><path d="M18 20v-10"/></svg>`))

	svgLine = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="m3 17 6-6 4 4 8-8"/></svg>`))

	svgChart = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="3" width="18" height="18" rx="4"/><path d="M8 16v-4"/><path d="M12 16V8"/><path d="M16 16v-6"/></svg>`))

	svgClose = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M18 6 6 18"/><path d="m6 6 12 12"/></svg>`))

	svgCopy = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><rect x="9" y="9" width="12" height="12" rx="2.5"/><path d="M5 15H4.5A1.5 1.5 0 0 1 3 13.5v-9A1.5 1.5 0 0 1 4.5 3h9A1.5 1.5 0 0 1 15 4.5V5"/></svg>`))

	svgCollapse = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 14h6v6"/><path d="M20 10h-6V4"/><path d="M14 10l7-7"/><path d="M3 21l7-7"/></svg>`))

	svgLock = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><rect x="4.5" y="10.5" width="15" height="10" rx="2.5"/><path d="M8 10.5V7.5a4 4 0 0 1 8 0v3"/></svg>`))

	svgMoon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><path d="M20 14.5A8 8 0 1 1 9.5 4a6.5 6.5 0 0 0 10.5 10.5z"/></svg>`))

	svgRestart = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M3 12a9 9 0 1 0 2.64-6.36"/><path d="M3 3v6h6"/></svg>`))

	svgLogout = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><path d="M9 21H5.5A2.5 2.5 0 0 1 3 18.5v-13A2.5 2.5 0 0 1 5.5 3H9"/><path d="m16 17 5-5-5-5"/><path d="M21 12H9"/></svg>`))

	svgExpand = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M15 3h6v6"/><path d="M9 21H3v-6"/><path d="M21 3l-7 7"/><path d="M3 21l7-7"/></svg>`))
)

var monoIconIDs = map[string]bool{
	"claude": true, "gemini": true, "opencode": true, "copilot": true, "qwen": true,
}

var iconBgFills = map[string]string{
	"cline": "#ffffff", "hermes": "#ffffff", "mux": "#000000", "amp": "#000000", "senpi": "#ffffff",
}

type loadedAgentIcon struct {
	svg  *ui.SVG
	bmp  *ui.Bitmap
	mono bool
	bg   string
}

type agentIconCache struct {
	items map[string]*loadedAgentIcon
}

func newAgentIconCache() *agentIconCache {
	return &agentIconCache{items: map[string]*loadedAgentIcon{}}
}

// PreloadedAgentIcons holds agent brand icons decoded off the main thread.
type PreloadedAgentIcons struct {
	items map[string]*loadedAgentIcon
}

// DecodeAllAgentIcons decodes every embedded agent brand icon (SVG/PNG).
// Safe to call from a background goroutine.
func DecodeAllAgentIcons() *PreloadedAgentIcons {
	out := &PreloadedAgentIcons{items: map[string]*loadedAgentIcon{}}
	entries, err := agentIconFS.ReadDir("agenticons")
	if err != nil {
		return out
	}
	for _, de := range entries {
		if de.IsDir() {
			continue
		}
		name := de.Name()
		var id string
		isSVG := false
		switch {
		case strings.HasSuffix(name, ".svg"):
			id = strings.TrimSuffix(name, ".svg")
			isSVG = true
		case strings.HasSuffix(name, ".png"):
			id = strings.TrimSuffix(name, ".png")
		default:
			continue
		}
		if _, exists := out.items[id]; exists && !isSVG {
			continue // prefer SVG if both exist
		}
		data, err := agentIconFS.ReadFile("agenticons/" + name)
		if err != nil {
			continue
		}
		entry := &loadedAgentIcon{
			mono: monoIconIDs[id],
			bg:   iconBgFills[id],
		}
		if isSVG {
			if s, err := ui.ParseSVG(data); err == nil {
				entry.svg = s
			}
		} else {
			if b, err := ui.DecodeBitmap(data); err == nil {
				entry.bmp = b
			}
		}
		out.items[id] = entry
	}
	return out
}

// InstallAgentIcons merges pre-decoded agent brand icons on the main thread.
func (p *Popup) InstallAgentIcons(pre *PreloadedAgentIcons) {
	if pre == nil {
		return
	}
	if p.agentIcons == nil {
		p.agentIcons = newAgentIconCache()
	}
	for id, entry := range pre.items {
		if _, ok := p.agentIcons.items[id]; !ok {
			p.agentIcons.items[id] = entry
		}
	}
}

func (ic *agentIconCache) get(clientID string) *loadedAgentIcon {
	id := usage.IconID(clientID)
	if v, ok := ic.items[id]; ok {
		return v
	}
	entry := &loadedAgentIcon{
		mono: monoIconIDs[id],
		bg:   iconBgFills[id],
	}
	if data, err := agentIconFS.ReadFile("agenticons/" + id + ".svg"); err == nil {
		if s, err := ui.ParseSVG(data); err == nil {
			entry.svg = s
		}
	} else if data, err := agentIconFS.ReadFile("agenticons/" + id + ".png"); err == nil {
		if b, err := ui.DecodeBitmap(data); err == nil {
			entry.bmp = b
		}
	}
	ic.items[id] = entry
	return entry
}

// agentBadge draws a crisp circular brand badge for a coding agent client.
func (p *Popup) agentBadge(c *ui.Context, clientID string, size float32) {
	if p.agentIcons == nil {
		p.agentIcons = newAgentIconCache()
	}
	drawAgentBadge(c, p.agentIcons, clientID, size)
}

func drawAgentBadge(c *ui.Context, icons *agentIconCache, clientID string, size float32) {
	info := usage.ClientInfo(clientID)
	ic := icons.get(clientID)
	rad := size / 2

	if ic.svg != nil {
		if ic.mono {
			bg := ui.Hex(info.Color)
			ui.Box(c).Size(size, size).Radius(rad).Background(bg).Center().Children(func() {
				ui.Icon(c, ic.svg).Size(size*0.66, size*0.66).TextColor(ui.RGB(255, 255, 255))
			})
			return
		}
		box := ui.Box(c).Size(size, size).Radius(rad).Clip().Center()
		if ic.bg != "" {
			box.Background(ui.Hex(ic.bg))
		}
		box.Children(func() {
			ui.Image(c, ic.svg).Size(size*0.86, size*0.86)
		})
		return
	}

	if ic.bmp != nil {
		box := ui.Box(c).Size(size, size).Radius(rad).Clip().Center()
		if ic.bg != "" {
			box.Background(ui.Hex(ic.bg))
		}
		inner := size
		if usage.IconID(clientID) == "cline" {
			inner = size * 0.82
		}
		box.Children(func() {
			ui.Image(c, ic.bmp).Size(inner, inner)
		})
		return
	}

	// Fallback: brand-colored disc with initial.
	ini := strings.ToUpper(string([]rune(info.ShortName + "?")[0]))
	ui.Box(c).Size(size, size).Radius(rad).Background(ui.Hex(info.Color)).Center().Children(func() {
		ui.Text(c, ini).FontSize(size * 0.56).FontWeight(700).TextColor(ui.RGB(255, 255, 255))
	})
}
