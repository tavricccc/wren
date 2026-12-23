package main

import (
	"testing"
	"time"
)

func TestFocusGuard(t *testing.T) {
	type step struct {
		at      time.Duration
		focused bool
		want    focusAction
	}
	cases := map[string][]step{
		"keeps while focused":        {{0, true, focusKeep}, {time.Hour, true, focusKeep}},
		"hides once focus is lost":   {{0, true, focusKeep}, {focusPoll, false, focusHide}},
		"retries, then gets focus":   {{0, false, focusRetry}, {focusPoll, true, focusKeep}, {time.Second, true, focusKeep}},
		"hides if refused the focus": {{0, false, focusRetry}, {focusGrace, false, focusHide}},
	}
	for name, steps := range cases {
		t.Run(name, func(t *testing.T) {
			start := time.Now()
			g := focusGuard{opened: start}
			for i, s := range steps {
				if got := g.check(s.focused, start.Add(s.at)); got != s.want {
					t.Errorf("step %d: got %v, want %v", i, got, s.want)
				}
			}
		})
	}
}
