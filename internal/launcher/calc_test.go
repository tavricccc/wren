package launcher

import "testing"

func TestCalc(t *testing.T) {
	ok := map[string]float64{
		"1+2": 3, "2*(3+4)": 14, "2^3^2": 512, "-3+5": 2, "10/4": 2.5, "7%3": 1,
		"1,000*2": 2000, "3×4": 12, "8÷2": 4, "= 2+2": 4, "2x3": 6, "(5)": 5,
	}
	for s, want := range ok {
		if v, good := Calc(s); !good || v != want {
			t.Errorf("%q = %v %v, want %v", s, v, good, want)
		}
	}
	for _, s := range []string{"", "42", "notepad", "1+", "(1+2", "1/0", "abc+1", "x"} {
		if v, good := Calc(s); good {
			t.Errorf("%q should not calculate, got %v", s, v)
		}
	}
	if FormatNumber(0.1+0.2) != "0.3" || FormatNumber(1e3) != "1000" {
		t.Errorf("format %s %s", FormatNumber(0.1+0.2), FormatNumber(1e3))
	}
}
