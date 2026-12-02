package launcher

import (
	"reflect"
	"testing"
)

func TestPinyinToZhuyin(t *testing.T) {
	cases := map[string][]string{
		"ji": {"ㄐㄧ"}, "shi": {"ㄕ"}, "ben": {"ㄅㄣ"}, "ju": {"ㄐㄩ"}, "xue": {"ㄒㄩㄝ"},
		"quan": {"ㄑㄩㄢ"}, "yong": {"ㄩㄥ"}, "zhong": {"ㄓㄨㄥ"}, "lu": {"ㄌㄨ", "ㄌㄩ"},
		"er": {"ㄦ"}, "wei": {"ㄨㄟ"}, "hui": {"ㄏㄨㄟ"}, "jiong": {"ㄐㄩㄥ"},
	}
	for py, want := range cases {
		if got := PinyinToZhuyin(py); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %v want %v", py, got, want)
		}
	}
}

func TestEveryReadingConverts(t *testing.T) {
	zhuyinOnce.Do(loadZhuyin)
	if len(zhuyinTable) < 20000 {
		t.Fatalf("table too small: %d", len(zhuyinTable))
	}
	if r := readings('記'); len(r) == 0 || r[0] != "ㄐㄧ" {
		t.Fatalf("記 → %v", r)
	}
}

func TestMatch(t *testing.T) {
	cases := []struct {
		name, q string
		ok      bool
	}{
		{"記事本", "ㄐㄕㄅ", true},      // initials
		{"記事本", "ㄐㄧㄕㄅㄣ", true},    // full, toneless
		{"記事本", "ㄐㄧˋㄕˋㄅㄣˇ", true}, // with tones
		{"記事本", "ㄐㄧㄕ", true},      // half typed
		{"記事本", "ㄐㄕㄅㄣ", true},     // mixed
		{"記事本", "rg1", true},      // zhuyin keys, IME off: ㄐㄕㄅ
		{"記事本", "ru4g4", true},    // ㄐㄧˋㄕˋ
		{"記事本", "ㄕㄅ", true},       // from the middle
		{"記事本", "ㄅㄐ", false},
		{"控制台", "ㄎㄓㄊ", true},
		{"Visual Studio Code", "vsc", true},
		{"Visual Studio Code", "studio", true},
		{"Visual Studio Code", "zzz", false},
		{"Google Chrome", "chr", true},
		{"小畫家", "ㄒㄏㄐ", true},
		{"設定", "ㄕㄉ", true},
	}
	for _, c := range cases {
		s, _ := NewName(c.name).Match(c.q)
		if (s > 0) != c.ok {
			t.Errorf("%s / %s: score %d", c.name, c.q, s)
		}
	}
	// prefix beats middle
	a, _ := NewName("記事本").Match("ㄐㄕ")
	b, _ := NewName("記事本").Match("ㄕㄅ")
	if a <= b {
		t.Errorf("prefix %d <= middle %d", a, b)
	}
	_, sp := NewName("Visual Studio Code").Match("vsc")
	if !reflect.DeepEqual(sp, []Span{{0, 1}, {7, 1}, {14, 1}}) {
		t.Errorf("spans %v", sp)
	}
}
