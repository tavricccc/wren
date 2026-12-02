package main

import (
	"fmt"
	"os"
	"time"

	"wingo/internal/sys"
)

func init() {
	if len(os.Args) < 2 || os.Args[1] != "sys" {
		return
	}
	s := sys.NewSampler()
	s.Sample()
	time.Sleep(time.Second)
	t0 := time.Now()
	st := s.Sample()
	fmt.Printf("took %v\n", time.Since(t0))
	fmt.Printf("CPU %.1f%% %.0fMHz cores=%d %.0f\n", st.CPU, st.CPUMHz, len(st.Cores), st.Cores)
	fmt.Printf("RAM %.1f/%.1fG\n", float64(st.MemUsed)/(1<<30), float64(st.MemTotal)/(1<<30))
	fmt.Printf("GPU %s %.1f%% VRAM %.1f/%.1fG temp %.0f power %.0fW procs=%d\n", st.GPUName, st.GPU, float64(st.VRAMUsed)/(1<<30), float64(st.VRAMTotal)/(1<<30), st.GPUTemp, st.GPUPowerW, len(st.GPUByPID))
	fmt.Printf("NET down %.0fK up %.0fK\n", st.NetDown/1024, st.NetUp/1024)
	fmt.Printf("DISK r %.0fK w %.0fK\n", st.DiskRead/1024, st.DiskWrite/1024)
	for _, d := range st.Drives {
		fmt.Printf("  %s %s %s %.0f/%.0fG\n", d.Root, d.Label, d.Kind, float64(d.Used)/(1<<30), float64(d.Total)/(1<<30))
	}
	os.Exit(0)
}
