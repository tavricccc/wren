package main

import (
	"math"
	"time"

	"github.com/egoist/mygo"

	"wingo/internal/glass"
	"wingo/internal/popup"
)

// motion moves a panel as Pane's glass host does: it enters scaling from
// 0.94 with a slight overshoot over 220 ms while it fades in over 120 ms,
// and leaves shrinking and fading over 120 ms; its height follows a
// critically damped spring, which keeps its speed when the target moves.
type motion struct {
	win    *mygo.Window
	g      *glass.Glass // nil: the content fades alone
	look   *popup.Look
	onShow func()
	onHide func()

	shown          bool
	scale, opacity float64
	from           [2]float64
	start          time.Time
	running        bool

	width           int
	h, v, target    float64
	resizing, sized bool
	lastTick        time.Time
}

const (
	enterScale = 0.94
	durNormal  = 220 * time.Millisecond
	durFast    = 120 * time.Millisecond
	durResize  = 360 * time.Millisecond
)

var (
	easeSpring = popup.EaseSpring
	easeSmooth = popup.EaseSmooth
)

// The shadow's room around a panel, in whole DIPs.
var (
	padX = int(popup.Pad[0] + popup.Pad[2])
	padY = int(popup.Pad[1] + popup.Pad[3])
)

// newMotion moves win, whose panel is width DIPs wide.
func newMotion(win *mygo.Window, g *glass.Glass, look *popup.Look, width int) *motion {
	m := &motion{win: win, g: g, look: look, width: width, scale: enterScale}
	m.apply()
	return m
}

func (m *motion) visible() bool { return m.shown }

func (m *motion) show() {
	if !m.win.IsVisible() {
		m.scale, m.opacity = enterScale, 0
		m.sized = false // it opens at the size its content asks for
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
	if !m.shown {
		return
	}
	m.shown = false
	if m.onHide != nil {
		m.onHide()
	}
	m.begin()
}

func (m *motion) toggle(show func()) {
	if m.shown {
		m.hide()
		return
	}
	show()
}

func (m *motion) begin() {
	m.from, m.start = [2]float64{m.scale, m.opacity}, time.Now()
	m.run()
}

// resize springs the content height toward h; the first one jumps.
func (m *motion) resize(h int) {
	m.target = float64(h)
	if !m.sized || !m.win.IsVisible() {
		m.sized, m.h, m.v = true, m.target, 0
		m.setSize()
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
	t := time.Since(m.start)
	dur, curve, toScale, toOpacity := durFast, easeSmooth, enterScale, 0.0
	if m.shown {
		dur, curve, toScale, toOpacity = durNormal, easeSpring, 1, 1
	}
	a := curve(min(1, float64(t)/float64(dur)))
	b := easeSmooth(min(1, float64(t)/float64(durFast)))
	m.scale = m.from[0] + (toScale-m.from[0])*a
	m.opacity = m.from[1] + (toOpacity-m.from[1])*b
	m.apply()
	fading := t < dur
	if !fading && !m.shown && m.win.IsVisible() {
		m.win.Hide()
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
	m.setSize()
}

func (m *motion) setSize() {
	h := int(math.Round(m.h))
	m.win.SetContentSize(m.width+padX, h+padY)
	if m.g != nil {
		m.g.Sync()
	}
}

func (m *motion) apply() {
	if m.g != nil {
		m.g.Set(float32(m.scale), float32(m.opacity))
	}
	m.look.Dim = float32(1 - m.opacity)
	m.win.Invalidate()
}
