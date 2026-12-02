// Package monitor runs the samplers on a goroutine and hands each sample
// to the UI.
package monitor

import (
	"time"

	"wingo/internal/proc"
	"wingo/internal/sys"
)

// Data is one combined sample.
type Data struct {
	Procs *proc.Snapshot
	Sys   sys.Stats
	User  string
}

// Run samples every interval and calls emit with each result, until stop
// is closed. emit is called from the sampling goroutine.
func Run(interval time.Duration, stop <-chan struct{}, emit func(*Data)) {
	ps := proc.NewSampler()
	ss := sys.NewSampler()
	defer ss.Close()
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		st := ss.Sample()
		snap, err := ps.Sample()
		if err == nil {
			for pid, g := range st.GPUByPID {
				if p := snap.ByPID[pid]; p != nil {
					p.GPU = g
				}
			}
			emit(&Data{Procs: snap, Sys: st, User: ps.User()})
		}
		select {
		case <-stop:
			return
		case <-t.C:
		}
	}
}
