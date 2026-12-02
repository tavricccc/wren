// Package winkey opens the launcher when the Windows key is pressed and
// released alone, in place of the Start menu, through a low-level
// keyboard hook. Win with another key, a mouse click or Ctrl, Alt or
// Shift keeps the system's meaning.
package winkey

const (
	vkLWin = 0x5B
	vkRWin = 0x5C
)

// tap recognizes a lone press of a Windows key: no other key and no
// mouse button between its press and release, and no Ctrl, Alt or Shift
// held as it went down. Autorepeat of the Win key does not break it, and
// pressing the other Win key does.
type tap struct {
	held    uint32 // the Win key down, or 0
	clean   bool
	mouseAt uint64 // mouse presses seen when it went down
}

func isWin(vk uint32) bool { return vk == vkLWin || vk == vkRWin }

// feed takes one key event; own marks input wingo sent itself. It
// reports a completed tap on the Win key's release.
func (t *tap) feed(vk uint32, down, own bool, mouse uint64, modifiers bool) bool {
	if own {
		if t.held != 0 && !isWin(vk) {
			t.clean = false
		}
		return false
	}
	if isWin(vk) {
		if down {
			if t.held == 0 {
				t.held, t.clean, t.mouseAt = vk, !modifiers, mouse
			} else if t.held != vk {
				t.clean = false
			}
			return false
		}
		ok := t.held == vk && t.clean && mouse == t.mouseAt
		t.held, t.clean = 0, false
		return ok
	}
	if down && t.held != 0 {
		t.clean = false
	}
	return false
}
