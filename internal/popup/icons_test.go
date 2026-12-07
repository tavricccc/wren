package popup

import "testing"

func TestDecodeAllAgentIcons(t *testing.T) {
	pre := DecodeAllAgentIcons()
	if pre == nil || len(pre.items) == 0 {
		t.Fatal("expected preloaded agent icons")
	}
	var decoded int
	for _, entry := range pre.items {
		if entry.svg != nil || entry.bmp != nil {
			decoded++
		}
	}
	if decoded != len(pre.items) {
		t.Fatalf("decoded %d of %d embedded agent icons", decoded, len(pre.items))
	}

	p := New()
	p.InstallAgentIcons(pre)
	if len(p.agentIcons.items) != len(pre.items) {
		t.Fatalf("installed %d icons, want %d", len(p.agentIcons.items), len(pre.items))
	}
}
