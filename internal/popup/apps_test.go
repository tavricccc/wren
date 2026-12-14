package popup

import (
	"testing"

	"wingo/internal/monitor"
	"wingo/internal/proc"
)

func TestAppsGroupByProgram(t *testing.T) {
	sp := `C:\Users\x\AppData\Roaming\Spotify\Spotify.exe`
	main := &proc.Process{Key: proc.Key{PID: 100, Created: 1}, Name: "Spotify.exe", Path: sp, CPU: 2, Mem: 100, NetRate: -1, GPU: -1}
	r1 := &proc.Process{Key: proc.Key{PID: 101, Created: 2}, Name: "Spotify.exe", Path: sp, CPU: 3, Mem: 50, NetRate: -1, GPU: 4,
		Cmd: `Spotify.exe --type=renderer`, Parent: main}
	r2 := &proc.Process{Key: proc.Key{PID: 99, Created: 3}, Name: "Spotify.exe", Path: sp, CPU: 1, Mem: 25, NetRate: -1, GPU: -1, Parent: main}
	nodeA := &proc.Process{Key: proc.Key{PID: 200, Created: 1}, Name: "node.exe", Path: `C:\node\node.exe`, Cmd: `node vite`}
	nodeB := &proc.Process{Key: proc.Key{PID: 201, Created: 1}, Name: "node.exe", Path: `C:\node\node.exe`, Cmd: `node next dev`}
	p := New()
	p.Data = &monitor.Data{Procs: &proc.Snapshot{List: []*proc.Process{r2, main, r1, nodeA, nodeB}}}

	apps := p.apps()
	if len(apps) != 3 {
		t.Fatalf("got %d apps, want 3 (Spotify, node · vite, node · next dev)", len(apps))
	}
	sp1 := apps[0]
	if len(sp1.procs) != 3 || sp1.lead != main {
		t.Fatalf("Spotify: %d procs, lead PID %d; want 3, lead 100", len(sp1.procs), sp1.lead.PID)
	}
	if sp1.sum.CPU != 6 || sp1.sum.Mem != 175 || sp1.sum.GPU != 4 || sp1.sum.NetRate != -1 {
		t.Fatalf("Spotify sum = CPU %v Mem %v GPU %v Net %v", sp1.sum.CPU, sp1.sum.Mem, sp1.sum.GPU, sp1.sum.NetRate)
	}
	if got := memberHint(r1, main); got != "PID 101 · renderer" {
		t.Fatalf("memberHint = %q", got)
	}

	p.filter = "renderer" // one member matching keeps the whole program
	if apps := p.apps(); len(apps) != 1 || len(apps[0].procs) != 3 {
		t.Fatalf("filtered: %d apps", len(apps))
	}
}
