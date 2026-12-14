package popup

import (
	"sync/atomic"
	"testing"
	"time"
)

func TestLauncherActivateHidesImmediatelyAndDeduplicates(t *testing.T) {
	l := NewLauncher()
	var hidden atomic.Bool
	var hideCount atomic.Int32
	var openCount atomic.Int32
	openedAfterHide := make(chan bool, 2)

	l.HideNow = func() {
		hideCount.Add(1)
		hidden.Store(true)
	}

	e := entry{
		id: "app:test",
		open: func() error {
			openCount.Add(1)
			openedAfterHide <- hidden.Load()
			return nil
		},
	}

	l.activate(e)
	// Must have hidden synchronously before activate returned.
	if !hidden.Load() || hideCount.Load() != 1 {
		t.Fatalf("expected immediate hide before return, hidden=%v hideCount=%d", hidden.Load(), hideCount.Load())
	}

	// Second activation before Reset must be ignored.
	l.activate(e)

	select {
	case wasHidden := <-openedAfterHide:
		if !wasHidden {
			t.Fatal("expected window to be hidden before open ran")
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for async open")
	}

	time.Sleep(20 * time.Millisecond)
	if openCount.Load() != 1 || hideCount.Load() != 1 {
		t.Fatalf("expected single launch, got open=%d hide=%d", openCount.Load(), hideCount.Load())
	}

	// After Reset, launching works again.
	l.Reset()
	l.activate(e)
	select {
	case <-openedAfterHide:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for second launch after Reset")
	}
	if openCount.Load() != 2 {
		t.Fatalf("expected openCount=2 after Reset, got %d", openCount.Load())
	}
}

func TestLauncherActivateDangerRequiresConfirm(t *testing.T) {
	l := NewLauncher()
	var hidden atomic.Bool
	opened := make(chan struct{}, 1)
	l.HideNow = func() { hidden.Store(true) }

	e := entry{
		id:     "kill:123",
		danger: true,
		open: func() error {
			opened <- struct{}{}
			return nil
		},
	}

	// First press arms without hiding or opening.
	l.activate(e)
	if hidden.Load() || l.launched {
		t.Fatal("first activation of danger entry should only arm, not hide or launch")
	}

	// Second press confirms, hides immediately, and launches.
	l.activate(e)
	if !hidden.Load() || !l.launched {
		t.Fatal("second activation of danger entry should hide and launch")
	}
	select {
	case <-opened:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for danger entry open")
	}
}

func TestGridMove(t *testing.T) {
	// 10 recent (lines 0-1) over 16 apps (lines 2-4), 7 per line.
	cases := []struct{ sel, d, split, n, want int }{
		{8, 1, 10, 26, 11},  // recent's short line into apps, same column
		{2, 1, 10, 26, 9},   // onto a short line: its last tile
		{9, -1, 10, 26, 2},  // back up
		{10, -1, 10, 26, 7}, // apps' first line up into recent
		{20, 1, 10, 26, 25}, // onto apps' short last line
		{25, 1, 10, 26, 1},  // wraps to the top
		{0, -1, 10, 26, 24}, // wraps to the bottom
		{3, 1, 0, 10, 9},    // no recent
	}
	for _, c := range cases {
		if got := gridMove(c.sel, c.d, c.split, c.n); got != c.want {
			t.Errorf("gridMove(%d, %d, %d, %d) = %d, want %d", c.sel, c.d, c.split, c.n, got, c.want)
		}
	}
}
