package popup

import "math"

// Pane's curves.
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
