package launcher

import (
	"os"
	"strings"
	"testing"
)

func TestSystemItems(t *testing.T) {
	seen := map[string]bool{}
	check := func(name, run string, aliases []string) {
		t.Helper()
		if seen[strings.ToLower(name)] {
			t.Errorf("%s: listed twice, the second is dropped", name)
		}
		seen[strings.ToLower(name)] = true
		if len(aliases) == 0 {
			t.Errorf("%s: no alias, which shows under it", name)
		}
	}
	for _, s := range systemItems {
		check(s.name, s.run, s.aliases)
		file, _, _ := strings.Cut(s.run, " ")
		if strings.Contains(file, ":") {
			continue
		}
		if !strings.Contains(file, ".") {
			file += ".exe"
		}
		for _, f := range []string{file, s.icon} {
			if _, err := os.Stat(iconPath(f)); err != nil && f != "gpedit.msc" && f != "lusrmgr.msc" && f != "secpol.msc" {
				t.Errorf("%s: %v", s.name, err) // the excluded are not in Windows Home
			}
		}
	}
	for _, p := range settingsPages {
		check(p.name, p.page, p.aliases)
	}
}

func TestControlItems(t *testing.T) {
	items, err := controlItems()
	if err != nil {
		t.Fatal(err)
	}
	pages, tasks := 0, 0
	for _, c := range items {
		if !c.task {
			pages++
			continue
		}
		tasks++
	}
	if pages < 10 || tasks < 50 {
		t.Fatalf("%d pages, %d tasks", pages, tasks)
	}
}

func TestMatchKeywords(t *testing.T) {
	k := splitKeywords("滑鼠;mouse; pointer;Double Click;")
	for q, want := range map[string]bool{"mouse": true, "mouse point": true, "滑鼠": true, "click": true, "mouse zzz": false, "ouse": false, "mo": false} {
		if matchKeywords(k, q) != want {
			t.Errorf("%q: want %v", q, want)
		}
	}
}
