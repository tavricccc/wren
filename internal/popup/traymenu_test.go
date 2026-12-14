package popup

import "testing"

func TestTrayMenuHeightFollowsItems(t *testing.T) {
	off := false
	m := NewTrayMenu()
	m.NoLauncher = func() bool { return off }
	full := m.Height()
	if full > TrayMenuMaxHeight {
		t.Fatalf("full menu %d taller than the window's %d", full, TrayMenuMaxHeight)
	}
	off = true
	if len(m.items()) != 4 {
		t.Fatalf("launcher off: %d items, want 4", len(m.items()))
	}
	if got := full - m.Height(); got != trayMenuRowH+trayMenuGap {
		t.Fatalf("launcher off shrinks the menu by %d, want one row", got)
	}
}
