package usage

import (
	"net/netip"
	"testing"
)

func TestShareAddress(t *testing.T) {
	for ip, public := range map[string]bool{
		"192.168.1.5": false, "10.2.3.4": false, "172.20.0.1": false, "100.124.1.2": false, "127.0.0.1": false,
		"26.187.0.1": true, "8.8.8.8": true, "100.128.0.1": true,
	} {
		if got := mayBePublic(netip.MustParseAddr(ip)); got != public {
			t.Errorf("%s public: %v", ip, got)
		}
	}
	if got := defaultShareIP([]ShareAddress{{IP: "26.1.1.1", Public: true}, {IP: "192.168.1.5"}, {IP: "10.0.0.1"}}); got != "192.168.1.5" {
		t.Errorf("default %q", got)
	}
	if got := defaultShareIP([]ShareAddress{{IP: "26.1.1.1", Public: true}}); got != "" {
		t.Errorf("chose a public address by itself: %q", got)
	}
}

// The payloads are the engine's own fixtures.
func TestSharePayloads(t *testing.T) {
	st, err := decodeEnvelope[ShareStatus]([]byte(`{"ok":true,"data":{"activeGrantCount":0,"bindHost":"127.0.0.1","bindPort":40001,"listening":true,"nodeLabel":"desk","running":true,"scopeApproved":true,"sharingEnabled":true}}`))
	if err != nil || !st.On || !st.Approved || !st.Listening || st.Port != 40001 || st.Name != "desk" {
		t.Errorf("status %+v %v", st, err)
	}
	inv, err := decodeEnvelope[ShareInvite]([]byte(`{"ok":true,"data":{"expiresAt":1622548800,"offerId":"01","pairUrl":"syrtis://pair?offer=TEST"}}`))
	if err != nil || inv.ID != "01" || inv.URL == "" || inv.ExpiresAt == 0 {
		t.Errorf("invite %v", err)
	}
	reqs, err := decodeEnvelope[[]ShareRequest]([]byte(`{"ok":true,"data":[{"expiresAt":1622548800,"pendingId":"01","sasCode":"0000-0000"}]}`))
	if err != nil || len(reqs) != 1 || reqs[0].ID != "01" || reqs[0].Code != "0000-0000" {
		t.Errorf("requests %+v %v", reqs, err)
	}
	gr, err := decodeEnvelope[[]ShareGrant]([]byte(`{"ok":true,"data":[{"createdAt":1622548800,"expiresAt":1622548800,"grantId":"05","peerFingerprint":"0000000000000006","state":"active"}]}`))
	if err != nil || len(gr) != 1 || gr[0].ID != "05" || gr[0].Fingerprint != "0000000000000006" || gr[0].State != "active" {
		t.Errorf("grants %+v %v", gr, err)
	}
}
