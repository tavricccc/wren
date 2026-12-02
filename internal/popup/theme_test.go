package popup

import "testing"

func TestRamp(t *testing.T) {
	for _, dark := range []bool{true, false} {
		p := paletteFor(dark, true, "ice")
		if p.load(30) != p.accent || p.load(85) != p.warn || p.load(99) != p.hot {
			t.Fatalf("dark=%v: load endpoints", dark)
		}
		mid := p.load(72)
		if mid == p.accent || mid == p.warn {
			t.Fatalf("dark=%v: 72%% should blend, got %v", dark, mid)
		}
		if p.gpuTemp(47) != p.accent || p.cpuTemp(95) != p.hot {
			t.Fatalf("dark=%v: temp endpoints", dark)
		}
	}
}
