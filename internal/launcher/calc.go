package launcher

import (
	"math"
	"strconv"
	"strings"
	"unicode"
)

// Calc evaluates an arithmetic expression: + - * / % ^, parentheses,
// unary minus, decimals; × ÷ and x between numbers work too. ok is false
// for anything else, and for a lone number, which is no calculation.
func Calc(s string) (v float64, ok bool) {
	s = strings.NewReplacer("×", "*", "÷", "/", "，", ",", "（", "(", "）", ")").Replace(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "=")))
	if s == "" || !strings.ContainsAny(s, "+-*/%^()x") {
		return 0, false
	}
	p := &calc{s: strings.ReplaceAll(s, ",", "")}
	v = p.sum()
	p.space()
	if p.err || p.i != len(p.s) || math.IsNaN(v) || math.IsInf(v, 0) || p.ops == 0 {
		return 0, false
	}
	return v, true
}

type calc struct {
	s   string
	i   int
	err bool
	ops int
}

func (p *calc) space() {
	for p.i < len(p.s) && p.s[p.i] == ' ' {
		p.i++
	}
}

func (p *calc) peek() byte {
	p.space()
	if p.i < len(p.s) {
		return p.s[p.i]
	}
	return 0
}

func (p *calc) sum() float64 {
	v := p.product()
	for {
		switch p.peek() {
		case '+':
			p.i++
			p.ops++
			v += p.product()
		case '-':
			p.i++
			p.ops++
			v -= p.product()
		default:
			return v
		}
	}
}

func (p *calc) product() float64 {
	v := p.power()
	for {
		switch p.peek() {
		case '*', 'x':
			p.i++
			p.ops++
			v *= p.power()
		case '/':
			p.i++
			p.ops++
			v /= p.power()
		case '%':
			p.i++
			p.ops++
			v = math.Mod(v, p.power())
		default:
			return v
		}
	}
}

func (p *calc) power() float64 {
	v := p.unary()
	if p.peek() == '^' {
		p.i++
		p.ops++
		return math.Pow(v, p.power()) // right-associative
	}
	return v
}

func (p *calc) unary() float64 {
	switch p.peek() {
	case '-':
		p.i++
		return -p.unary()
	case '+':
		p.i++
		return p.unary()
	case '(':
		p.i++
		p.ops++
		v := p.sum()
		if p.peek() != ')' {
			p.err = true
			return 0
		}
		p.i++
		return v
	}
	start := p.i
	for p.i < len(p.s) && (unicode.IsDigit(rune(p.s[p.i])) || p.s[p.i] == '.') {
		p.i++
	}
	v, err := strconv.ParseFloat(p.s[start:p.i], 64)
	if err != nil {
		p.err = true
	}
	return v
}

// FormatNumber shows a result without float noise.
func FormatNumber(v float64) string {
	if v == math.Trunc(v) && math.Abs(v) < 1e15 {
		return strconv.FormatFloat(v, 'f', 0, 64)
	}
	return strconv.FormatFloat(v, 'g', 12, 64)
}
