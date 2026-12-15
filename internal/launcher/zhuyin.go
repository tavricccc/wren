package launcher

import (
	_ "embed"
	"strconv"
	"strings"
	"sync"
)

// pinyin.tsv: code point (hex) TAB toneless pinyin readings, comma
// separated. Derived from Unicode Unihan (see third_party/Unicode-LICENSE.txt),
// copied from Pane (https://github.com/LBEILC/Pane).
// ü is written u (lü → lu), so lu/nu get both
// readings.
//
//go:embed data/pinyin.tsv
var pinyinTSV string

var (
	zhuyinOnce  sync.Once
	zhuyinTable map[rune][]string
)

// readings returns the toneless zhuyin readings of a Han character.
func readings(r rune) []string {
	zhuyinOnce.Do(loadZhuyin)
	return zhuyinTable[r]
}

func loadZhuyin() {
	zhuyinTable = make(map[rune][]string, 45000)
	for _, line := range strings.Split(pinyinTSV, "\n") {
		cp, py, ok := strings.Cut(strings.TrimSpace(line), "\t")
		if !ok {
			continue
		}
		v, err := strconv.ParseUint(cp, 16, 32)
		if err != nil {
			continue
		}
		var zs []string
		for _, p := range strings.Split(py, ",") {
			for _, z := range PinyinToZhuyin(p) {
				if !contains(zs, z) {
					zs = append(zs, z)
				}
			}
		}
		zhuyinTable[rune(v)] = zs
	}
}

func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

var initials = []struct{ py, zy string }{
	{"zh", "ㄓ"}, {"ch", "ㄔ"}, {"sh", "ㄕ"},
	{"b", "ㄅ"}, {"p", "ㄆ"}, {"m", "ㄇ"}, {"f", "ㄈ"}, {"d", "ㄉ"}, {"t", "ㄊ"}, {"n", "ㄋ"}, {"l", "ㄌ"},
	{"g", "ㄍ"}, {"k", "ㄎ"}, {"h", "ㄏ"}, {"j", "ㄐ"}, {"q", "ㄑ"}, {"x", "ㄒ"},
	{"r", "ㄖ"}, {"z", "ㄗ"}, {"c", "ㄘ"}, {"s", "ㄙ"},
}

var finals = map[string]string{
	"a": "ㄚ", "o": "ㄛ", "e": "ㄜ", "ai": "ㄞ", "ei": "ㄟ", "ao": "ㄠ", "ou": "ㄡ",
	"an": "ㄢ", "en": "ㄣ", "ang": "ㄤ", "eng": "ㄥ", "ong": "ㄨㄥ", "er": "ㄦ",
	"i": "ㄧ", "ia": "ㄧㄚ", "ie": "ㄧㄝ", "iao": "ㄧㄠ", "iu": "ㄧㄡ", "ian": "ㄧㄢ",
	"in": "ㄧㄣ", "iang": "ㄧㄤ", "ing": "ㄧㄥ", "iong": "ㄩㄥ", "io": "ㄧㄛ",
	"u": "ㄨ", "ua": "ㄨㄚ", "uo": "ㄨㄛ", "uai": "ㄨㄞ", "ui": "ㄨㄟ", "uan": "ㄨㄢ",
	"un": "ㄨㄣ", "uang": "ㄨㄤ", "ue": "ㄩㄝ", "v": "ㄩ", "ve": "ㄩㄝ",
}

var whole = map[string]string{
	"yi": "ㄧ", "ya": "ㄧㄚ", "yo": "ㄧㄛ", "ye": "ㄧㄝ", "yai": "ㄧㄞ", "yao": "ㄧㄠ", "you": "ㄧㄡ",
	"yan": "ㄧㄢ", "yin": "ㄧㄣ", "yang": "ㄧㄤ", "ying": "ㄧㄥ", "yong": "ㄩㄥ",
	"yu": "ㄩ", "yue": "ㄩㄝ", "yuan": "ㄩㄢ", "yun": "ㄩㄣ",
	"wu": "ㄨ", "wa": "ㄨㄚ", "wo": "ㄨㄛ", "wai": "ㄨㄞ", "wei": "ㄨㄟ", "wan": "ㄨㄢ",
	"wen": "ㄨㄣ", "wang": "ㄨㄤ", "weng": "ㄨㄥ", "wong": "ㄨㄥ",
	"m": "ㄇ", "n": "ㄋ", "ng": "ㄫ", "hm": "ㄏㄇ", "hng": "ㄏㄫ", "r": "ㄦ", "e": "ㄜ", "ê": "ㄝ",
}

// PinyinToZhuyin converts one toneless pinyin syllable; an ambiguous
// one (lu = ㄌㄨ or ㄌㄩ, since the table drops ü) gives both.
func PinyinToZhuyin(py string) []string {
	py = strings.ToLower(strings.TrimSpace(py))
	if py == "" {
		return nil
	}
	if z, ok := whole[py]; ok {
		return []string{z}
	}
	for _, in := range initials {
		rest, ok := strings.CutPrefix(py, in.py)
		if !ok {
			continue
		}
		switch {
		case rest == "":
			return []string{in.zy}
		case rest == "i" && strings.Contains("zh ch sh r z c s", in.py):
			return []string{in.zy} // zhi chi shi ri zi ci si
		}
		if in.py == "j" || in.py == "q" || in.py == "x" {
			// u after j q x is ü
			switch rest {
			case "u":
				rest = "v"
			case "ue":
				rest = "ve"
			case "uan":
				return []string{in.zy + "ㄩㄢ"}
			case "un":
				return []string{in.zy + "ㄩㄣ"}
			}
		}
		f, ok := finals[rest]
		if !ok {
			return nil
		}
		out := []string{in.zy + f}
		if (in.py == "l" || in.py == "n") && rest == "u" {
			out = append(out, in.zy+"ㄩ")
		}
		if (in.py == "l" || in.py == "n") && rest == "ue" {
			out = []string{in.zy + "ㄩㄝ"}
		}
		return out
	}
	if f, ok := finals[py]; ok {
		return []string{f}
	}
	return nil
}

// keyZhuyin is the standard (大千) layout: what each key types with the
// IME's English mode off. Tone keys map to tone marks.
var keyZhuyin = map[rune]rune{
	'1': 'ㄅ', 'q': 'ㄆ', 'a': 'ㄇ', 'z': 'ㄈ', '2': 'ㄉ', 'w': 'ㄊ', 's': 'ㄋ', 'x': 'ㄌ',
	'e': 'ㄍ', 'd': 'ㄎ', 'c': 'ㄏ', 'r': 'ㄐ', 'f': 'ㄑ', 'v': 'ㄒ', '5': 'ㄓ', 't': 'ㄔ',
	'g': 'ㄕ', 'b': 'ㄖ', 'y': 'ㄗ', 'h': 'ㄘ', 'n': 'ㄙ', 'u': 'ㄧ', 'j': 'ㄨ', 'm': 'ㄩ',
	'8': 'ㄚ', 'i': 'ㄛ', 'k': 'ㄜ', ',': 'ㄝ', '9': 'ㄞ', 'o': 'ㄟ', 'l': 'ㄠ', '.': 'ㄡ',
	'0': 'ㄢ', 'p': 'ㄣ', ';': 'ㄤ', '/': 'ㄥ', '-': 'ㄦ',
	'3': 'ˇ', '4': 'ˋ', '6': 'ˊ', '7': '˙',
}

// KeysToZhuyin reads a query typed on the zhuyin layout with the IME off;
// ok is false when some key has no zhuyin.
func KeysToZhuyin(q string) (string, bool) {
	var b strings.Builder
	for _, r := range strings.ToLower(q) {
		z, ok := keyZhuyin[r]
		if !ok {
			if r == ' ' {
				continue // first tone
			}
			return "", false
		}
		b.WriteRune(z)
	}
	return b.String(), true
}

// isZhuyin reports whether r is a bopomofo letter or tone mark.
func isZhuyin(r rune) bool {
	return r >= 0x3105 && r <= 0x312F || r >= 0x31A0 && r <= 0x31BF || isTone(r)
}

func isTone(r rune) bool { return r == 'ˊ' || r == 'ˇ' || r == 'ˋ' || r == '˙' || r == 'ˉ' }

// stripTones drops tone marks and spaces: tones are optional in queries.
func stripTones(q string) string {
	return strings.Map(func(r rune) rune {
		if isTone(r) || r == ' ' {
			return -1
		}
		return r
	}, q)
}
