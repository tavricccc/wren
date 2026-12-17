package popup

import "testing"

func TestUsageTabExpands(t *testing.T) {
	p := New()
	check := func(step string, view int, expanded bool) {
		t.Helper()
		if p.view != view || p.expanded != expanded {
			t.Fatalf("%s: view %d expanded %v, want %d %v", step, p.view, p.expanded, view, expanded)
		}
	}
	p.SetView(2, false)
	check("agents", 2, false)
	p.SetView(viewUsage, false)
	check("usage", viewUsage, true)
	p.SetView(3, false)
	check("leave usage", 3, false)

	p.SetView(viewUsage, false)
	p.SetExpanded(false, false)
	check("collapse on usage", 3, false)

	p.SetExpanded(true, false)
	p.SetView(viewUsage, false)
	p.SetView(0, false)
	check("leave usage, expanded by hand", 0, true)
}
