// Probe prints what the samplers see, for checking collectors on a real machine.
package main

import (
	"fmt"
	"sort"
	"time"

	"wingo/internal/proc"
)

func main() {
	s := proc.NewSampler()
	s.Sample()
	time.Sleep(time.Second)
	t0 := time.Now()
	snap, err := s.Sample()
	if err != nil {
		panic(err)
	}
	fmt.Printf("%d procs in %v, user %q\n", len(snap.List), time.Since(t0), s.User())
	for _, g := range snap.Groups {
		fmt.Printf("== %s (%d)\n", g.Label(), len(g.Procs))
		for _, p := range g.Procs {
			fmt.Printf("   %-28s %v %6.1f%% %5dM up %v  cwd=%s\n", p.Short(), p.Ports, p.CPU, p.Mem>>20, p.Uptime(snap.At).Round(time.Minute), p.Cwd)
		}
	}
	l := snap.List
	sort.Slice(l, func(i, j int) bool { return l[i].CPU > l[j].CPU })
	fmt.Println("== top cpu")
	for _, p := range l[:8] {
		fmt.Printf("   %-28s %6.1f%% limited=%v\n", p.Short(), p.CPU, p.Limited)
	}
}
