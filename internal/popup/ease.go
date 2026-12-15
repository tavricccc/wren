package popup

import (
	"math"
	"time"
)

// Easing curves, with the values Pane uses (https://github.com/LBEILC/Pane,
// GPL-3.0); Spring below follows its resize spring.
var (
	EaseSpring = Bezier(0.34, 1.36, 0.64, 1) // entrances: a slight bounce
	EaseSmooth = Bezier(0.2, 0, 0, 1)        // exits and fades
)

// Bezier is CSS's cubic-bezier(x1, y1, x2, y2) as a function of time.
func Bezier(x1, y1, x2, y2 float64) func(float64) float64 {
	at := func(a, b, t float64) float64 { return 3*a*t*(1-t)*(1-t) + 3*b*t*t*(1-t) + t*t*t }
	slope := func(a, b, t float64) float64 {
		return 3*a*(1-t)*(1-t) + 6*(b-a)*t*(1-t) + 3*(1-b)*t*t
	}
	return func(x float64) float64 {
		if x <= 0 || x >= 1 {
			return x
		}
		t := x
		for range 8 { // Newton's method on x(t) = x
			s := slope(x1, x2, t)
			if math.Abs(s) < 1e-6 {
				break
			}
			t -= (at(x1, x2, t) - x) / s
		}
		t = max(0, min(1, t))
		return at(y1, y2, t)
	}
}

// Spring follows a target value, critically damped: about 99% of the way
// in its duration, without overshoot, picking up from wherever it is when
// the target moves.
type Spring struct {
	X, v, target float64
	at           time.Time
	ready        bool
}

// SpringDur is how long a Spring takes to settle.
const SpringDur = 320 * time.Millisecond

// To sets the target; the first target, or one with jump, is taken at once.
func (s *Spring) To(target float64, jump bool) {
	if !s.ready || jump {
		s.X, s.v, s.target, s.ready = target, 0, target, true
		return
	}
	if target != s.target && s.X == s.target {
		s.at = time.Now()
	}
	s.target = target
}

// Step advances the spring to now; it reports whether it still moves.
func (s *Spring) Step() bool {
	if !s.ready || s.X == s.target {
		return false
	}
	now := time.Now()
	dt := min(0.05, now.Sub(s.at).Seconds())
	s.at = now
	omega := 6.6 / SpringDur.Seconds()
	d := s.X - s.target
	e := math.Exp(-omega * dt)
	k := (s.v + omega*d) * dt
	s.X, s.v = s.target+(d+k)*e, (s.v-omega*k)*e
	if math.Abs(s.X-s.target) < 0.3 && math.Abs(s.v) < 1 {
		s.X, s.v = s.target, 0
		return false
	}
	return true
}

// Reset forgets the value, so that the next target is taken at once.
func (s *Spring) Reset() { s.ready = false }
