package main

import (
	"fmt"
	"os"
	"strings"

	"wingo/internal/proc"
)

func init() {
	if len(os.Args) < 2 || os.Args[1] != "chain" {
		return
	}
	s := proc.NewSampler()
	snap, _ := s.Sample()
	for _, p := range snap.List {
		if strings.EqualFold(p.Name, "claude.exe") || (p.Parent != nil && strings.EqualFold(p.Parent.Name, "claude.exe")) {
			var names []string
			for _, q := range p.Chain() {
				names = append(names, q.Name)
			}
			fmt.Println(strings.Join(names, " > "))
			fmt.Println("   ", p.Cmd)
		}
	}
	os.Exit(0)
}
