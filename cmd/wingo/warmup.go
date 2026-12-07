package main

import (
	"cmp"
	"log"
	"os"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"wingo/internal/monitor"
	"wingo/internal/popup"
	"wingo/internal/proc"
	"wingo/internal/usage"
)

// warmupState tracks one-time startup warmup stages so each window/tab is
// pre-rendered and its icons/fonts are cached before the user opens it.
type warmupState struct {
	panelMu      sync.Mutex
	launcherDone atomic.Bool
	monitorDone  atomic.Bool
	usageDone    atomic.Bool
}

// startWarmup kicks off background preloading of embedded agent icons, system
// font enumeration, the tray menu window, and the settings page.
func (a *app) startWarmup() {
	if os.Getenv("WINGO_SHOT") != "" {
		return
	}
	go func() {
		t0 := time.Now()
		// 1. Decode all embedded agent SVG/PNG icons off the main thread.
		agentIcons := popup.DecodeAllAgentIcons()
		// 2. Enumerate system font families off the main thread.
		fonts, monoFonts := popup.CollectFontChoices()

		ack := make(chan struct{}, 1)
		mygo.RunOnMain(func() {
			a.pop.InstallAgentIcons(agentIcons)
			a.pop.PreloadFonts(fonts, monoFonts)
			ack <- struct{}{}
		})
		<-ack

		// 3. Warm up the tray right-click menu layout, SVG icons, and fonts.
		a.warmFrame(a.trayWin, func() bool {
			if a.quitting || a.tmo.visible() {
				return false
			}
			a.trayMenu.Reset()
			a.trayMenu.Accent = a.pop.Accent
			return true
		}, nil)

		// 4. Warm up the in-popup Settings page (widgets, font picker, agent dirs).
		a.warm.panelMu.Lock()
		a.warmFrame(a.panel, func() bool {
			if a.quitting || a.pmo.visible() {
				return false
			}
			a.pop.ResetToSettings()
			return true
		}, func() {
			if !a.pmo.visible() {
				a.pop.Reset()
			}
		})
		a.warm.panelMu.Unlock()

		if os.Getenv("WINGO_DEBUG") != "" {
			log.Printf("warmup: static assets + tray + settings in %v", time.Since(t0).Round(time.Millisecond))
		}
	}()
}

// warmLauncher preloads the launcher's initial grid icons and renders one
// hidden frame so the grid layout, text shaping, and window height are ready.
func (a *app) warmLauncher() {
	if os.Getenv("WINGO_SHOT") != "" || !a.warm.launcherDone.CompareAndSwap(false, true) {
		return
	}
	go func() {
		t0 := time.Now()
		pathsCh := make(chan []string, 1)
		mygo.RunOnMain(func() {
			pathsCh <- a.lau.RecentIconPaths()
		})
		paths := <-pathsCh

		// Preload both recent-grid (36 DIP) and search-row (28 DIP) icon sizes.
		gridBmps := preloadFileIcons(paths, 36)
		rowBmps := preloadFileIcons(paths, 28)

		ack := make(chan struct{}, 1)
		mygo.RunOnMain(func() {
			a.lau.InstallIcons(36, gridBmps)
			a.lau.InstallIcons(28, rowBmps)
			ack <- struct{}{}
		})
		<-ack

		a.warmFrame(a.lwin, func() bool {
			if a.quitting || a.lmo.visible() {
				return false
			}
			a.lau.Reset()
			a.lau.Accent = a.pop.Accent
			return true
		}, nil)

		if os.Getenv("WINGO_DEBUG") != "" {
			log.Printf("warmup: launcher (%d icons) in %v", len(paths), time.Since(t0).Round(time.Millisecond))
		}
	}()
}

// warmMonitor preloads icons for top processes and renders hidden frames of
// the Monitor, Agents, and Ports tabs on the first sample.
func (a *app) warmMonitor(d *monitor.Data) {
	if d == nil || os.Getenv("WINGO_SHOT") != "" || !a.warm.monitorDone.CompareAndSwap(false, true) {
		return
	}
	go func() {
		t0 := time.Now()
		paths := collectProcessIconPaths(d, 48)
		bmps := preloadFileIcons(paths, 16)

		ack := make(chan struct{}, 1)
		mygo.RunOnMain(func() {
			a.pop.InstallIcons(bmps)
			ack <- struct{}{}
		})
		<-ack

		// Warm up Agents (2), Ports (3), then leave the panel on Monitor (0).
		a.warm.panelMu.Lock()
		defer a.warm.panelMu.Unlock()
		for _, view := range []int{2, 3, 0} {
			v := view
			ok := a.warmFrame(a.panel, func() bool {
				if a.quitting || a.pmo.visible() {
					return false
				}
				a.pop.Reset()
				a.pop.Data = a.data
				a.pop.Usage = a.usageSnap
				a.pop.SetView(v)
				return true
			}, nil)
			if !ok {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}

		if os.Getenv("WINGO_DEBUG") != "" {
			log.Printf("warmup: monitor/agents/ports (%d icons) in %v", len(paths), time.Since(t0).Round(time.Millisecond))
		}
	}()
}

// warmUsage renders hidden frames of the Usage tab across all 5 lenses once
// the initial usage snapshot finishes loading.
func (a *app) warmUsage(snap *usage.Snapshot) {
	if snap == nil || snap.Loading || snap.Graph == nil || os.Getenv("WINGO_SHOT") != "" {
		return
	}
	if !a.warm.usageDone.CompareAndSwap(false, true) {
		return
	}
	go func() {
		t0 := time.Now()
		a.warm.panelMu.Lock()
		defer a.warm.panelMu.Unlock()
		for lens := 0; lens < 5; lens++ {
			l := lens
			ok := a.warmFrame(a.panel, func() bool {
				if a.quitting || a.pmo.visible() {
					return false
				}
				a.pop.Reset()
				a.pop.Data = a.data
				a.pop.Usage = a.usageSnap
				a.pop.SetView(1)
				a.pop.SetUsageLens(l)
				return true
			}, nil)
			if !ok {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}

		// Restore default Monitor tab & Overview lens while still hidden.
		a.warmFrame(a.panel, func() bool {
			if a.quitting || a.pmo.visible() {
				return false
			}
			a.pop.Reset()
			a.pop.Data = a.data
			a.pop.Usage = a.usageSnap
			a.pop.SetView(0)
			a.pop.SetUsageLens(0)
			return true
		}, nil)

		if os.Getenv("WINGO_DEBUG") != "" {
			log.Printf("warmup: usage (5 lenses) in %v", time.Since(t0).Round(time.Millisecond))
		}
	}()
}

// warmFrame mutates state via win.Update (which marks the hidden surface dirty)
// and then synchronously triggers a full layout + paint pass via CapturePage.
func (a *app) warmFrame(win *mygo.Window, prepare func() bool, restore func()) bool {
	if win == nil {
		return false
	}
	ready := make(chan bool, 1)
	win.Update(func() {
		ready <- prepare()
	})
	if !<-ready {
		return false
	}
	_, _ = win.CapturePage()
	if restore != nil {
		done := make(chan struct{}, 1)
		win.Update(func() {
			restore()
			done <- struct{}{}
		})
		<-done
	}
	return true
}

// preloadFileIcons fetches and decodes file icons for paths at the given DIP size.
// Shell.FileIcon hops briefly to the main thread per item; PNG decoding runs off it.
func preloadFileIcons(paths []string, size float32) map[string]*ui.Bitmap {
	out := make(map[string]*ui.Bitmap, len(paths))
	px := int(size * 2)
	for _, p := range paths {
		if p == "" {
			continue
		}
		var bmp *ui.Bitmap
		if data, err := mygo.Shell.FileIcon(p, px); err == nil {
			bmp, _ = ui.DecodeBitmap(data)
		}
		out[p] = bmp
	}
	return out
}

// collectProcessIconPaths picks unique executable paths for the most visible
// processes across CPU, memory, GPU, agents, and listening ports.
func collectProcessIconPaths(d *monitor.Data, limit int) []string {
	if d == nil || d.Procs == nil || len(d.Procs.List) == 0 {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	add := func(p *proc.Process) {
		if len(out) >= limit || p == nil || p.Path == "" || seen[p.Path] {
			return
		}
		seen[p.Path] = true
		out = append(out, p.Path)
	}

	// Agents and listening ports first.
	for _, p := range d.Procs.List {
		if proc.AgentOf(p) != nil || len(p.Ports) > 0 {
			add(p)
		}
	}
	// Top processes by memory and CPU.
	byMem := slices.Clone(d.Procs.List)
	slices.SortFunc(byMem, func(a, b *proc.Process) int { return cmp.Compare(b.Mem, a.Mem) })
	for _, p := range byMem {
		add(p)
	}
	byCPU := slices.Clone(d.Procs.List)
	slices.SortFunc(byCPU, func(a, b *proc.Process) int { return cmp.Compare(b.CPU, a.CPU) })
	for _, p := range byCPU {
		add(p)
	}
	return out
}
