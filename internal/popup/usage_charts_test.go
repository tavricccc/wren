package popup

import (
	"testing"

	"wingo/internal/usage"
)

func TestHitTestBarSegment(t *testing.T) {
	bar := usage.DayBar{
		Date:        "2026-12-03",
		TotalTokens: 1000,
		TotalCost:   10,
		Segments: []usage.DaySegment{
			{Key: "m0", Label: "model-a", Tokens: 600, Cost: 6}, // bottom (60%)
			{Key: "m1", Label: "model-b", Tokens: 400, Cost: 4}, // top (40%)
		},
	}

	const chartH = float32(104) // usableH = 100, baseline at y = 103
	segs := layoutBarSegments(bar, usage.MetricTokens, 1000, chartH)
	if len(segs) != 2 {
		t.Fatalf("expected 2 segments, got %d", len(segs))
	}

	// Pointer in bottom segment (m0)
	mid0 := (segs[0].top + segs[0].bottom) / 2
	if got := hitTestBarSegment(bar, usage.MetricTokens, 1000, chartH, mid0); got != 0 {
		t.Fatalf("expected segment 0 at y=%v, got %d", mid0, got)
	}

	// Pointer at the very bottom edge (y = chartH) should still hit segment 0
	if got := hitTestBarSegment(bar, usage.MetricTokens, 1000, chartH, chartH); got != 0 {
		t.Fatalf("expected segment 0 at bottom edge, got %d", got)
	}

	// Pointer in top segment (m1)
	mid1 := (segs[1].top + segs[1].bottom) / 2
	if got := hitTestBarSegment(bar, usage.MetricTokens, 1000, chartH, mid1); got != 1 {
		t.Fatalf("expected segment 1 at y=%v, got %d", mid1, got)
	}

	// Pointer above the bar (when maxVal is 2x total, bar occupies lower half)
	if got := hitTestBarSegment(bar, usage.MetricTokens, 2000, chartH, 10); got != -1 {
		t.Fatalf("expected -1 above bar, got %d", got)
	}

	// Empty bar
	if got := hitTestBarSegment(usage.DayBar{Date: "2026-12-02"}, usage.MetricTokens, 1000, chartH, 50); got != -1 {
		t.Fatalf("expected -1 for empty bar, got %d", got)
	}
}

func TestSortBarSegmentsForTooltip(t *testing.T) {
	segs := []usage.DaySegment{
		{Key: "a", Label: "A", Tokens: 100, Cost: 1},
		{Key: "b", Label: "B", Tokens: 500, Cost: 5},
		{Key: "c", Label: "C", Tokens: 300, Cost: 3},
		{Key: "d", Label: "D", Tokens: 50, Cost: 0.5},
	}

	shown, extra, extraTok, extraCost := sortBarSegmentsForTooltip(segs, usage.MetricTokens, "d", 3)
	if len(shown) != 3 {
		t.Fatalf("expected 3 shown segments, got %d", len(shown))
	}
	if shown[0].Key != "b" || shown[1].Key != "c" || shown[2].Key != "d" {
		t.Fatalf("expected [b c d] with hovered 'd' preserved, got [%s %s %s]", shown[0].Key, shown[1].Key, shown[2].Key)
	}
	if extra != 1 || extraTok != 100 || extraCost != 1 {
		t.Fatalf("unexpected overflow: extra=%d tok=%d cost=%v", extra, extraTok, extraCost)
	}
}
