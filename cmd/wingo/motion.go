package main

import (
	"math"
	"time"

	"github.com/egoist/mygo"

	"wingo/internal/popup"
)

// motion animates a panel's entrance and exit by sliding it vertically
// into place (with a gentle spring on enter and smooth glide on exit) while
// fading its content; its height follows a critically damped spring. The
// window is the panel with its shell's room for the shadow around it:
// anchors and sizes are the panel's.
type motion struct {
	win    *mygo.Window
	look   *popup.Look
	shell  popup.Shell
	onShow func()
	onHide func()
	// onHidden runs once the window is gone, after its exit.
	onHidden func()

	shown           bool
	baseX, baseY    int
	slideDY         float64 // initial vertical offset on enter (positive = slide up from below)
	offset, opacity float64
	from            [2]float64
	start           time.Time
	running         bool

	width           int
	h, v, target    float64
	resizing, sized bool
	lastTick        time.Time
}

const (
	durNormal = 200 * time.Millisecond
	durFast   = 110 * time.Millisecond
	durResize = 320 * time.Millisecond
)

var (
	easeSpring = popup.EaseSpring
	easeSmooth = popup.EaseSmooth
)

// newMotion moves win, whose panel is width by height DIPs inside shell.
// Dim starts at 0.998 (opacity 0.002 > 0.001) so the window's initial hidden
// GPU frame actually paints—warming D3D11 pipelines, fonts, and the shared
// glyph atlas—while remaining visually invisible when first uncloaked.
func newMotion(win *mygo.Window, look *popup.Look, shell popup.Shell, width, height int) *motion {
	m := &motion{win: win, look: look, shell: shell, width: width, h: float64(height)}
	m.look.Dim = 0.998
	return m
}

// visible reports whether the panel is shown; a nil motion (a feature
// turned off) never is.
func (m *motion) visible() bool { return m != nil && m.shown }

// setAnchor records the panel's resting screen coordinates and slide direction.
func (m *motion) setAnchor(x, y int, slideDY float64) {
	m.baseX, m.baseY, m.slideDY = x, y, slideDY
}

func (m *motion) show() {
	if !m.win.IsVisible() {
		m.offset, m.opacity = m.slideDY, 0
		m.sized = false // opens at the size its content asks for
		m.apply()
		m.win.Show()
	}
	m.win.Focus()
	wasShown := m.shown
	m.shown = true
	if !wasShown && m.onShow != nil {
		m.onShow()
	}
	m.begin()
}

func (m *motion) hide() {
	if !m.visible() {
		return
	}
	m.shown = false
	if m.onHide != nil {
		m.onHide()
	}
	m.begin()
}

// hideNow dismisses the window immediately without waiting for the fade-out,
// used when launching an item so the window vanishes before the target starts.
func (m *motion) hideNow() {
	if m == nil {
		return
	}
	wasShown := m.shown
	m.shown = false
	m.resizing = false
	m.start = time.Time{}
	m.opacity = 0
	m.offset = m.slideDY * 0.7
	m.look.Dim = 1
	m.hideWindow()
	if wasShown && m.onHide != nil {
		m.onHide()
	}
}

func (m *motion) hideWindow() {
	if !m.win.IsVisible() {
		return
	}
	m.win.Hide()
	if m.onHidden != nil {
		m.onHidden()
	}
}

func (m *motion) toggle(show func()) {
	if m.shown {
		m.hide()
		return
	}
	show()
}

func (m *motion) begin() {
	m.from, m.start = [2]float64{m.offset, m.opacity}, time.Now()
	m.run()
}

// resize springs the content height toward h; the first one jumps.
func (m *motion) resize(h int) {
	m.target = float64(h)
	if !m.sized || !m.win.IsVisible() {
		m.sized, m.h, m.v = true, m.target, 0
		m.setBounds()
		return
	}
	if !m.resizing {
		m.v, m.lastTick = 0, time.Now()
	}
	m.resizing = true
	m.run()
}

func (m *motion) run() {
	if m.running {
		return
	}
	m.running = true
	go func() {
		for {
			time.Sleep(8 * time.Millisecond)
			more := make(chan bool, 1)
			mygo.RunOnMain(func() { more <- m.step() })
			if !<-more {
				return
			}
		}
	}()
}

// step advances the animations; it reports whether any goes on.
func (m *motion) step() bool {
	if !m.shown && !m.win.IsVisible() {
		m.running = false
		return false
	}
	t := time.Since(m.start)
	dur, curve, toOffset, toOpacity := durFast, easeSmooth, m.slideDY*0.7, 0.0
	if m.shown {
		dur, curve, toOffset, toOpacity = durNormal, easeSpring, 0, 1
	}
	a := curve(min(1, float64(t)/float64(dur)))
	b := easeSmooth(min(1, float64(t)/float64(durFast)))
	m.offset = m.from[0] + (toOffset-m.from[0])*a
	m.opacity = m.from[1] + (toOpacity-m.from[1])*b
	m.apply()
	fading := t < dur
	if !fading && !m.shown {
		m.hideWindow()
	}
	if m.resizing {
		m.stepResize()
	}
	if !fading && !m.resizing {
		m.running = false
		return false
	}
	return true
}

func (m *motion) stepResize() {
	now := time.Now()
	dt := min(0.05, now.Sub(m.lastTick).Seconds())
	m.lastTick = now
	omega := 6.6 / durResize.Seconds() // about 99% of the way in durResize
	d := m.h - m.target
	e := math.Exp(-omega * dt)
	k := (m.v + omega*d) * dt
	m.h, m.v = m.target+(d+k)*e, (m.v-omega*k)*e
	if math.Abs(m.h-m.target) < 0.3 && math.Abs(m.v) < 1 {
		m.h, m.resizing = m.target, false
	}
	m.setBounds()
}

// setBounds places the window with its size, never the position alone:
// that would keep the size the window has, which is wrong after a hidden
// window went from one display to another of a different scale.
func (m *motion) setBounds() {
	m.win.SetBounds(mygo.Rectangle{
		X:      m.baseX - int(m.shell.Pad[0]),
		Y:      m.baseY - int(m.shell.Pad[1]) + int(math.Round(m.offset)),
		Width:  m.width + m.shell.PadX(),
		Height: int(math.Round(m.h)) + m.shell.PadY(),
	})
}

func (m *motion) apply() {
	m.setBounds()
	m.look.Dim = float32(1 - m.opacity)
	m.win.Invalidate()
}
