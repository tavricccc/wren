// Package monitor runs the samplers on a goroutine and hands each sample
// to the UI.
package monitor

import (
	"time"

	"wingo/internal/proc"
	"wingo/internal/svc"
	"wingo/internal/sys"
)

// Data is one combined sample.
type Data struct {
	Procs *proc.Snapshot
	Sys   sys.Stats
	User  string
	Svc   bool // wingo-svc answered
}

// Run samples every interval and calls emit with each result, until stop
// is closed. emit is called from the sampling goroutine.
func Run(interval time.Duration, stop <-chan struct{}, emit func(*Data)) {
	ps := proc.NewSampler()
	ss := sys.NewSampler()
	defer ss.Close()
	sc := svc.NewClient(interval)
	var (
		last   *svc.Reading // the reading rates were last computed from
		prevAt time.Time
		rates  map[uint32]float64
	)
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
			d := &Data{Procs: snap, Sys: st, User: ps.User()}
			if r := sc.Latest(); r != nil {
				d.Svc = true
				if st.CPUTemp == 0 {
					d.Sys.CPUTemp = r.CPUTemp
				}
				// the client polls on its own clock: a reading seen
				// before keeps the rates it gave
				if r != last {
					if last != nil {
						rates = netRates(r.Net, last.Net, time.Since(prevAt))
					}
					last, prevAt = r, time.Now()
				}
				for _, p := range snap.List {
					p.NetRate = rates[p.PID]
				}
			}
			emit(d)
		}
		select {
		case <-stop:
			return
		case <-t.C:
		}
	}
}

// netRates is each process's bytes per second between two readings.
func netRates(cur, prev map[uint32][2]uint64, dt time.Duration) map[uint32]float64 {
	out := map[uint32]float64{}
	for pid, c := range cur {
		o, ok := prev[pid]
		if !ok || c[0] < o[0] || c[1] < o[1] || dt <= 0 {
			continue
		}
		out[pid] = float64(c[0]-o[0]+c[1]-o[1]) / dt.Seconds()
	}
	return out
}
