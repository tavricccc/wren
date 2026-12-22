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
	p.SetView(viewAgents, false)
	check("agents", viewAgents, false)
	p.SetView(ViewUsage, false)
	check("usage", ViewUsage, true)
	p.SetView(viewPorts, false)
	check("leave usage", viewPorts, false)

	p.SetView(ViewUsage, false)
	p.SetExpanded(false, false)
	check("collapse on usage", viewPorts, false)

	p.SetExpanded(true, false)
	p.SetView(ViewUsage, false)
	p.SetView(viewMonitor, false)
	check("leave usage, expanded by hand", viewMonitor, true)
}
