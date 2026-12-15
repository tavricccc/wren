package main

import (
	"cmp"
	"log"
	"os"
	"slices"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"

	"wingo/internal/monitor"
	"wingo/internal/popup"
	"wingo/internal/proc"
)

// warmupState tracks one-time background preload stages so icons and fonts
// are cached off the main thread before the user opens a window.
type warmupState struct {
	launcherDone atomic.Bool
	monitorDone  atomic.Bool
}

// startWarmup preloads embedded agent brand icons and enumerates system font
// families off the main thread.
func (a *app) startWarmup() {
	if os.Getenv("WINGO_SHOT") != "" {
		return
	}
	go func() {
		t0 := time.Now()
		agentIcons := popup.DecodeAllAgentIcons()
		fonts, monoFonts := popup.CollectFontChoices()

		mygo.RunOnMain(func() {
			a.pop.InstallAgentIcons(agentIcons)
			a.pop.PreloadFonts(fonts, monoFonts)
		})

		if os.Getenv("WINGO_DEBUG") != "" {
			log.Printf("warmup: static assets in %v", time.Since(t0).Round(time.Millisecond))
		}
	}()
}

// warmLauncher preloads all launcher app icons off the main thread (visible
// recent/top apps first, then the remaining apps in batches) using the STA
// icon worker pool.
func (a *app) warmLauncher() {
	if os.Getenv("WINGO_SHOT") != "" || !a.warm.launcherDone.CompareAndSwap(false, true) {
		return
	}
	go func() {
		t0 := time.Now()
		var paths []string
		var px int
		ready := make(chan struct{})
		mygo.RunOnMain(func() {
			paths, px = a.lau.AllIconPaths(), a.lau.IconPx()
			close(ready)
		})
		<-ready
		if len(paths) == 0 {
			return
		}

		// Install the first batch (recent + top all-apps) promptly, then load
		// the rest in chunks so the opening view has icons ready immediately.
		const batchSize = 35
		for i := 0; i < len(paths); i += batchSize {
			if a.quitting {
				return
			}
			end := min(i+batchSize, len(paths))
			bmps := popup.LoadFileIcons(paths[i:end], px)
			ack := make(chan struct{}, 1)
			mygo.RunOnMain(func() {
				a.lau.InstallIcons(bmps)
				if a.lmo.visible() {
					a.lwin.Invalidate()
				}
				ack <- struct{}{}
			})
			<-ack
		}
		mygo.RunOnMain(a.trimSoon)

		if os.Getenv("WINGO_DEBUG") != "" {
			log.Printf("warmup: launcher (%d icons) in %v", len(paths), time.Since(t0).Round(time.Millisecond))
		}
	}()
}

// warmMonitor preloads icons for top processes off the main thread on the
// first monitor sample.
func (a *app) warmMonitor(d *monitor.Data) {
	if d == nil || os.Getenv("WINGO_SHOT") != "" || !a.warm.monitorDone.CompareAndSwap(false, true) {
		return
	}
	go func() {
		t0 := time.Now()
		paths := collectProcessIconPaths(d, 48)
		if len(paths) == 0 {
			return
		}
		bmps := popup.LoadFileIcons(paths, 32)
		mygo.RunOnMain(func() {
			a.pop.InstallIcons(bmps)
			if a.pmo.visible() {
				a.panel.Invalidate()
			}
		})

		if os.Getenv("WINGO_DEBUG") != "" {
			log.Printf("warmup: monitor (%d icons) in %v", len(paths), time.Since(t0).Round(time.Millisecond))
		}
	}()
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
