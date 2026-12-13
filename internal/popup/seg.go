package popup

import (
	"strconv"
	"time"

	"github.com/egoist/mygo/ui"
)

// segStyle shapes a segmented control.
type segStyle struct {
	W, H   float32 // W 0: as wide as its cells
	Pad    float32 // around the cells, inside the track
	Gap    float32
	Radius float32 // the track's; the knob's is Radius - Pad
	PadX   float32 // inside each cell
	Equal  bool    // cells share the width evenly
}

// segAnim is a segmented control's knob: where it slides from and the
// cells' places, relative to the track, as last drawn.
type segAnim struct {
	sel   int
	from  ui.Rect
	at    time.Time
	track ui.Rect
	cells []ui.Rect
	knob  ui.Rect // where the knob was last drawn
}

// segs holds every segmented control's knob, by key; views run on the main
// thread only.
var segs = map[string]*segAnim{}

func lerpRect(a, b ui.Rect, k float32) ui.Rect {
	return ui.Rect{X: a.X + (b.X-a.X)*k, Y: a.Y + (b.Y-a.Y)*k, W: a.W + (b.W-a.W)*k, H: a.H + (b.H-a.H)*k}
}

// segControl draws n cells on a track with a knob that slides to the
// selected one; cell fills cell i, told whether it is selected and whether
// the pointer is over it. It returns the cell clicked, or -1.
func segControl(c *ui.Context, key string, pal *palette, s segStyle, n, sel int, cell func(i int, active, hovered bool)) int {
	st := segs[key]
	if st == nil {
		st = &segAnim{sel: sel}
		segs[key] = st
	}
	if len(st.cells) != n {
		st.cells = make([]ui.Rect, n)
	}
	if sel != st.sel {
		st.from, st.sel, st.at = st.knob, sel, time.Now()
	}
	known := sel >= 0 && sel < n && st.cells[sel].W > 0
	k := float32(1)
	if known && st.from.W > 0 {
		k = float32(EaseSpring(min(1, float64(time.Since(st.at))/float64(tabSlide))))
		if k < 1 {
			c.Invalidate()
		}
	}

	clicked := -1
	track := ui.Row(c.Key(key)).Height(s.H).Padding(s.Pad).Gap(s.Gap).Radius(s.Radius).Background(pal.chip).AlignItems(ui.Stretch)
	if s.W > 0 {
		track.Width(s.W)
	}
	track.Draw(func(pt *ui.Painter, r ui.Rect) {
		st.track = r
		if !known {
			return
		}
		to := st.cells[sel]
		knob := to
		if st.from.W > 0 && k < 1 {
			knob = lerpRect(st.from, to, k)
		}
		st.knob = knob
		pt.Fill(ui.Rect{X: r.X + knob.X, Y: r.Y + knob.Y, W: knob.W, H: knob.H}, pal.segOn, max(0, s.Radius-s.Pad))
	})
	track.Children(func() {
		for i := range n {
			el := ui.Row(c.Key(key + "_" + strconv.Itoa(i))).PaddingX(s.PadX).Gap(5).Justify(ui.Center).AlignItems(ui.Center).
				Radius(max(0, s.Radius-s.Pad)).Cursor(ui.CursorPointer)
			if s.Equal {
				el.Grow(1).Basis(0).MinWidth(0)
			}
			if i == sel && !known {
				el.Background(pal.segOn) // until the cells are measured
			}
			el.Draw(func(_ *ui.Painter, r ui.Rect) {
				st.cells[i] = ui.Rect{X: r.X - st.track.X, Y: r.Y - st.track.Y, W: r.W, H: r.H}
				if i == sel && !known {
					c.Invalidate()
				}
			})
			hov := el.Hovered()
			el.Children(func() { cell(i, i == sel, hov) })
			if el.Clicked() && i != sel {
				clicked = i
			}
		}
	})
	return clicked
}

// segText is a cell's label, bright when selected or under the pointer.
func segText(c *ui.Context, pal *palette, s string, size float32, active, hovered bool) ui.Element {
	t := ui.Text(c, s).FontSize(size).FontWeight(500).SingleLine()
	if !active && !hovered {
		t.TextColor(pal.muted)
	} else {
		t.TextColor(pal.text)
	}
	return t
}
