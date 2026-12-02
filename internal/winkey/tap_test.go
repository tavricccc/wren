package winkey

import "testing"

func TestTap(t *testing.T) {
	type ev struct {
		vk         uint32
		down, own  bool
		mouse      uint64
		mods, want bool
	}
	cases := map[string][]ev{
		"alone":          {{vkLWin, true, false, 0, false, false}, {vkLWin, false, false, 0, false, true}},
		"autorepeat":     {{vkLWin, true, false, 0, false, false}, {vkLWin, true, false, 0, false, false}, {vkLWin, false, false, 0, false, true}},
		"win+e":          {{vkLWin, true, false, 0, false, false}, {0x45, true, false, 0, false, false}, {0x45, false, false, 0, false, false}, {vkLWin, false, false, 0, false, false}},
		"ctrl held":      {{vkLWin, true, false, 0, true, false}, {vkLWin, false, false, 0, true, false}},
		"click between":  {{vkLWin, true, false, 0, false, false}, {vkLWin, false, false, 1, false, false}},
		"both win keys":  {{vkLWin, true, false, 0, false, false}, {vkRWin, true, false, 0, false, false}, {vkLWin, false, false, 0, false, false}},
		"own key inside": {{vkLWin, true, false, 0, false, false}, {0xE8, true, true, 0, false, false}, {vkLWin, false, false, 0, false, false}},
		"right win":      {{vkRWin, true, false, 0, false, false}, {vkRWin, false, false, 0, false, true}},
	}
	for name, evs := range cases {
		var tp tap
		for i, e := range evs {
			if got := tp.feed(e.vk, e.down, e.own, e.mouse, e.mods); got != e.want {
				t.Errorf("%s: event %d got %v", name, i, got)
			}
		}
	}
	// a tap after a combination still works
	var tp tap
	tp.feed(vkLWin, true, false, 0, false)
	tp.feed(0x45, true, false, 0, false)
	tp.feed(vkLWin, false, false, 0, false)
	tp.feed(vkLWin, true, false, 0, false)
	if !tp.feed(vkLWin, false, false, 0, false) {
		t.Error("tap after combination")
	}
}
