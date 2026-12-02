package launcher

import (
	"strings"
	"unicode"
)

// Span is a highlighted range of a display name, in runes.
type Span struct{ Start, Len int }

// Name is a display name prepared for matching: its runes and, for Han
// characters, their zhuyin readings.
type Name struct {
	Text   string
	runes  []rune
	lower  []rune
	tokens []token // non-space runes
	words  []int   // indexes into tokens where a Latin word starts
}

type token struct {
	pos      int      // rune index in Text
	zhuyin   [][]rune // readings, nil for non-Han
	latin    rune     // lower-case rune for non-Han
	wordHead bool
}

// NewName prepares s for matching.
func NewName(s string) *Name {
	n := &Name{Text: s, runes: []rune(s)}
	n.lower = []rune(strings.ToLower(s))
	if len(n.lower) != len(n.runes) {
		n.lower = make([]rune, len(n.runes))
		for i, r := range n.runes {
			n.lower[i] = unicode.ToLower(r)
		}
	}
	prevLatin := false
	for i, r := range n.runes {
		if unicode.IsSpace(r) || r == '-' || r == '_' || r == '.' {
			prevLatin = false
			continue
		}
		t := token{pos: i}
		if zs := readings(r); len(zs) > 0 {
			for _, z := range zs {
				t.zhuyin = append(t.zhuyin, []rune(z))
			}
			t.wordHead = true
			prevLatin = false
		} else {
			t.latin = n.lower[i]
			// a word starts after a separator, at a Han character, or at
			// an upper-case letter after a lower-case one (camelCase)
			t.wordHead = !prevLatin || unicode.IsUpper(r) && i > 0 && unicode.IsLower(n.runes[i-1])
			prevLatin = true
		}
		if t.wordHead {
			n.words = append(n.words, len(n.tokens))
		}
		n.tokens = append(n.tokens, t)
	}
	return n
}

// Match scores a query against the name: 0 means no match. Higher is
// better; spans say what to highlight.
func (n *Name) Match(query string) (int, []Span) {
	q := []rune(strings.ToLower(strings.TrimSpace(query)))
	if len(q) == 0 {
		return 0, nil
	}
	zq := false
	for _, r := range q {
		if isZhuyin(r) {
			zq = true
			break
		}
	}
	best, spans := 0, []Span(nil)
	try := func(s int, sp []Span) {
		if s > best {
			best, spans = s, sp
		}
	}
	if !zq {
		if i := indexRunes(n.lower, q); i == 0 {
			try(100, []Span{{0, len(q)}})
		} else if i > 0 {
			if n.isWordStart(i) {
				try(85, []Span{{i, len(q)}})
			} else {
				try(60, []Span{{i, len(q)}})
			}
		}
		if s, sp := n.initials(q); s > 0 {
			try(s, sp)
		}
		if s, sp := n.subsequence(q); s > 0 {
			try(s, sp)
		}
		// the same keys on the zhuyin layout, IME off
		if z, ok := KeysToZhuyin(string(q)); ok {
			if s, sp := n.zhuyin([]rune(stripTones(z))); s > 0 {
				try(s-5, sp)
			}
		}
	} else if s, sp := n.zhuyin([]rune(stripTones(string(q)))); s > 0 {
		try(s, sp)
	}
	return best, spans
}

func (n *Name) isWordStart(i int) bool {
	for _, w := range n.words {
		if n.tokens[w].pos == i {
			return true
		}
	}
	return false
}

func indexRunes(s, sub []rune) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		ok := true
		for j := range sub {
			if s[i+j] != sub[j] {
				ok = false
				break
			}
		}
		if ok {
			return i
		}
	}
	return -1
}

// initials matches the first letters of words: "vsc" → Visual Studio Code.
func (n *Name) initials(q []rune) (int, []Span) {
	if len(q) < 2 || len(n.words) < len(q) {
		return 0, nil
	}
	for start := 0; start+len(q) <= len(n.words); start++ {
		ok := true
		var sp []Span
		for j, r := range q {
			t := n.tokens[n.words[start+j]]
			if t.zhuyin != nil || t.latin != r {
				ok = false
				break
			}
			sp = append(sp, Span{t.pos, 1})
		}
		if ok {
			if start == 0 {
				return 80, sp
			}
			return 55, sp
		}
	}
	return 0, nil
}

// subsequence: the query's letters appear in order.
func (n *Name) subsequence(q []rune) (int, []Span) {
	if len(q) < 2 {
		return 0, nil
	}
	var sp []Span
	j := 0
	for i, r := range n.lower {
		if j < len(q) && r == q[j] {
			sp = appendSpan(sp, i)
			j++
		}
	}
	if j < len(q) {
		return 0, nil
	}
	return 15, sp
}

func appendSpan(sp []Span, i int) []Span {
	if l := len(sp); l > 0 && sp[l-1].Start+sp[l-1].Len == i {
		sp[l-1].Len++
		return sp
	}
	return append(sp, Span{i, 1})
}

// zhuyin matches a toneless zhuyin query over consecutive Han tokens.
// Each character consumes a non-empty prefix of one of its readings, so
// initials (ㄐㄕㄅ), full syllables (ㄐㄧㄕㄅㄣ), half-typed ones and mixes
// all match. A match from the first character scores higher.
func (n *Name) zhuyin(q []rune) (int, []Span) {
	if len(q) == 0 {
		return 0, nil
	}
	type state struct{ tok, pos int }
	for start := range n.tokens {
		if n.tokens[start].zhuyin == nil {
			continue
		}
		failed := map[state]bool{}
		var walk func(tok, pos int) int // returns last token index, or -1
		walk = func(tok, pos int) int {
			if pos == len(q) {
				return tok - 1
			}
			if tok >= len(n.tokens) || n.tokens[tok].zhuyin == nil || failed[state{tok, pos}] {
				return -1
			}
			for _, rd := range n.tokens[tok].zhuyin {
				// longest prefix first: full syllables before initials
				for k := min(len(rd), len(q)-pos); k >= 1; k-- {
					if !equalRunes(rd[:k], q[pos:pos+k]) {
						continue
					}
					if end := walk(tok+1, pos+k); end >= 0 {
						return end
					}
				}
			}
			failed[state{tok, pos}] = true
			return -1
		}
		if end := walk(start, 0); end >= 0 {
			var sp []Span
			for t := start; t <= end; t++ {
				sp = appendSpan(sp, n.tokens[t].pos)
			}
			if start == 0 {
				return 90, sp
			}
			return 65, sp
		}
	}
	return 0, nil
}

func equalRunes(a, b []rune) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
