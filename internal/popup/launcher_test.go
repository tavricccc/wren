package popup

import (
	"sync/atomic"
	"testing"
	"time"

	"wingo/internal/everything"
	"wingo/internal/launcher"
)

func TestLauncherActivateHidesImmediatelyAndDeduplicates(t *testing.T) {
	l := NewLauncher(LauncherIconSize)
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
	l := NewLauncher(LauncherIconSize)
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

func TestLauncherMemory(t *testing.T) {
	t.Setenv("AppData", t.TempDir())
	l := NewLauncher(LauncherIconSize)
	l.Memory = launcher.LoadMemory()
	l.HideNow = func() {}
	l.files = []everything.Hit{{Path: `C:\a\notes.txt`}, {Path: `C:\b\notes.txt`}}

	rows := l.searchRows("notes")
	if rows[0].id != `file:C:\a\notes.txt` || rows[0].section != "檔案" {
		t.Fatalf("nothing remembered yet: first %q in %q", rows[0].id, rows[0].section)
	}
	l.query = "Notes "
	picked := rows[1]
	picked.open = func() error { return nil }
	l.activate(picked)
	deadline := time.Now().Add(time.Second)
	for l.Memory.Len() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}

	rows = l.searchRows("notes")
	if rows[0].id != `file:C:\b\notes.txt` || rows[0].section != "最佳結果" {
		t.Fatalf("remembered file not first: %q in %q", rows[0].id, rows[0].section)
	}
	n := 0
	for _, e := range rows {
		if e.id == rows[0].id {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("best result shown %d times", n)
	}
	if rows := l.searchRows("1+2"); rows[0].section != "計算" {
		t.Fatal("a sum stays first")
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

func TestLauncherContextMenuItemsAndClamp(t *testing.T) {
	l := NewLauncher(LauncherIconSize)
	e := entry{
		id:        "app:test",
		verb:      "開啟",
		open:      func() error { return nil },
		openAdmin: func() error { return nil },
		reveal:    func() {},
		copyPath:  `C:\Program Files\Test\test.exe`,
	}
	items := l.contextItems(e)
	if len(items) != 4 {
		t.Fatalf("expected 4 context items, got %d", len(items))
	}
	wantIDs := []string{"open", "admin", "reveal", "copy_path"}
	for i, want := range wantIDs {
		if items[i].id != want {
			t.Errorf("item[%d].id = %q, want %q", i, items[i].id, want)
		}
	}
	if !items[2].divider {
		t.Error("expected divider before reveal")
	}

	// Open near bottom-right corner; menu position must be clamped inside panel bounds.
	l.ptrX = LauncherWidth - 10
	l.ptrY = LauncherMaxHeight - 10
	l.openMenu(e)
	if !l.menu.open {
		t.Fatal("expected menu to be open")
	}
	if l.menu.x+ctxMenuWidth > LauncherWidth-8 {
		t.Errorf("menu x=%v overflows panel width %d", l.menu.x, LauncherWidth)
	}
	if l.menu.y+l.menu.height() > LauncherMaxHeight-8 {
		t.Errorf("menu y=%v h=%v overflows panel max height %d", l.menu.y, l.menu.height(), LauncherMaxHeight)
	}

	// Reset must close the menu.
	l.Reset()
	if l.menu.open {
		t.Fatal("expected Reset to close menu")
	}
}
