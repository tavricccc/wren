package usage

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The links that count are those in force and of this identity.
func TestReadEngineSelf(t *testing.T) {
	dir := t.TempDir()
	private, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	me := hex.EncodeToString(private.PublicKey().Bytes())
	a, b, c := strings.Repeat("a1", 32), strings.Repeat("b2", 32), strings.Repeat("c3", 32)
	write := func(name, s string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := readEngineSelf(dir); err == nil {
		t.Error("read a store that is not there")
	}
	write("state.json", fmt.Sprintf(`{"schema":1,"identityPrivate":"%x",
		"config":{"bindHost":"192.168.1.5","bindPort":50000,"nodeLabel":"desk","sharingEnabled":true},
		"grants":[{"grantId":"g1","initiatorStatic":"%s","state":"active","createdAt":5,"expiresAt":4951031883000},
			{"grantId":"g2","initiatorStatic":"%s","state":"revoked","createdAt":5,"expiresAt":4951031883000}]}`, private.Bytes(), a, b))
	self, err := readEngineSelf(dir)
	if err != nil || len(self.Links) != 1 || self.Links[0] != (groupLink{Key: a, At: 5, Grant: "g1"}) || self.Name != "desk" || self.Host != "192.168.1.5" || self.Port != 50000 {
		t.Fatalf("%+v %v", self.Links, err)
	}
	write("peers.json", fmt.Sprintf(`{"schema":1,"peers":[
		{"responderStatic":"%s","initiatorStatic":"%s","host":"h","port":7,"state":"active","createdAt":6,"expiresAt":4951031883000},
		{"responderStatic":"%s","initiatorStatic":"%s","host":"h","port":7,"state":"active","createdAt":6,"expiresAt":4951031883000},
		{"responderStatic":"%s","initiatorStatic":"%s","host":"h","port":7,"state":"active","createdAt":6,"expiresAt":7}]}`, a, me, b, c, c, me))
	self, err = readEngineSelf(dir)
	if err != nil || len(self.Links) != 2 || self.Links[1] != (groupLink{Key: a, At: 6, Host: "h", Port: 7}) {
		t.Fatalf("%+v %v", self.Links, err)
	}
	write("state.json", `{"identityPrivate":"secret`)
	if _, err := readEngineSelf(dir); err == nil || strings.Contains(err.Error(), "secret") {
		t.Errorf("broken store: %v", err)
	}
}
