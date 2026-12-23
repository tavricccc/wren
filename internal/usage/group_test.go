package usage

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/hex"
	"net"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// testNode is a group member with a made-up log and links.
type testNode struct {
	*group
	t *testing.T

	meMu sync.Mutex
	me   groupSelf
	msgs []WindowMessage
}

func freePort(t *testing.T) int {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

func newNode(t *testing.T, name string) *testNode {
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	n := &testNode{t: t, me: groupSelf{Private: key, Name: name, Host: "127.0.0.1", Port: freePort(t)}}
	n.group = newGroup(
		func() (groupSelf, error) { n.meMu.Lock(); defer n.meMu.Unlock(); return n.me, nil },
		func() ([]WindowMessage, error) { n.meMu.Lock(); defer n.meMu.Unlock(); return n.msgs, nil },
		filepath.Join(t.TempDir(), "group.gz"), func() {})
	t.Cleanup(n.close)
	return n
}

func (n *testNode) id() string { return hex.EncodeToString(n.me.Private.PublicKey().Bytes()) }

func (n *testNode) link(l groupLink) {
	n.meMu.Lock()
	defer n.meMu.Unlock()
	n.me.Links = append(n.me.Links[:len(n.me.Links):len(n.me.Links)], l)
}

func (n *testNode) log(msgs ...WindowMessage) {
	n.meMu.Lock()
	defer n.meMu.Unlock()
	n.msgs = msgs
}

// pair links two nodes as the engine does: b read a's invitation, so only b
// knows an address.
func pair(a, b *testNode, at time.Time) {
	a.link(groupLink{Key: b.id(), At: at.UnixMilli()})
	b.link(groupLink{Key: a.id(), At: at.UnixMilli(), Host: a.me.Host, Port: a.me.Port})
}

// round syncs n, whose log has aged.
func (n *testNode) round() {
	n.t.Helper()
	n.mu.Lock()
	if n.own != nil {
		old := *n.own
		old.AsOf = 0
		n.own = &old
	}
	n.mu.Unlock()
	if err := n.sync(true); err != nil {
		n.t.Fatal(err)
	}
}

func (n *testNode) tokens() map[string]int64 {
	out := map[string]int64{}
	for _, d := range n.devices(time.Now()) {
		for _, m := range d.Messages {
			out[d.Name] += m.Tokens()
		}
	}
	return out
}

func msg(ago time.Duration, model string, tokens int64) WindowMessage {
	return WindowMessage{Timestamp: time.Now().Add(-ago).UnixMilli(), Client: "claude", ProviderID: "anthropic", ModelID: model, Input: tokens, Cost: 0.1}
}

// One link carries both devices' messages both ways, as they were.
func TestGroupBothWays(t *testing.T) {
	a, b := newNode(t, "a"), newNode(t, "b")
	pair(a, b, time.Now().Add(-time.Hour))
	a.log(msg(time.Second, "opus", 10), msg(50*time.Hour, "haiku", 5))
	b.log(msg(time.Second, "opus", 100), msg(time.Second, "sonnet", 200))
	a.round()
	b.round()
	if got := a.tokens(); got["b"] != 300 {
		t.Errorf("a has %v", got)
	}
	if got := b.tokens(); got["a"] != 15 {
		t.Errorf("b has %v", got)
	}
	dev := a.devices(time.Now())[0]
	d := BuildDash(append(append([]WindowMessage{}, a.msgs...), dev.Messages...), nil, DashQuery{Range: Range7d, Now: time.Now()})
	if d.Estimated || len(d.Series) != 3 || d.Total.Tokens != 315 || dev.Problem() != "" {
		t.Errorf("dash %+v, problem %q", d.Total, dev.Problem())
	}

	b.log(append(b.msgs, msg(0, "opus", 1000))...)
	b.round()
	if got := a.tokens(); got["b"] != 1300 {
		t.Errorf("after a new message a has %v", got)
	}

	// the group outlives a restart, and devices that are off
	b.close()
	a.save(true)
	again := newGroup(a.source, a.scan, a.file, func() {})
	if err := again.refreshSelf(); err != nil {
		t.Fatal(err)
	}
	devs := again.devices(time.Now().Add(time.Hour))
	if len(devs) != 1 || devs[0].Problem() != "離線" || len(devs[0].Messages) != 3 {
		t.Errorf("after a restart %+v", devs)
	}
}

// Only the hours that changed are asked for.
func TestGroupAsksForChanges(t *testing.T) {
	a, b := newNode(t, "a"), newNode(t, "b")
	pair(a, b, time.Now().Add(-time.Hour))
	old, now := msg(50*time.Hour, "x", 1), msg(0, "x", 1)
	b.log(old, now)
	a.round()
	b.round()
	b.log(old, now, now)
	b.mu.Lock()
	b.own = nil
	b.mu.Unlock()
	if err := b.refreshOwn(0); err != nil {
		t.Fatal(err)
	}
	d := b.digest(true)
	if w := a.wants(&d); len(w) != 1 || len(w[b.id()]) != 1 || w[b.id()][0] != now.Timestamp/hourMs {
		t.Errorf("asks for %v", w)
	}
}

// a and c are linked to b only, and have each other's usage all the same.
func TestGroupPassesOn(t *testing.T) {
	a, b, c := newNode(t, "a"), newNode(t, "b"), newNode(t, "c")
	at := time.Now().Add(-time.Hour)
	pair(b, a, at)
	pair(b, c, at)
	a.log(msg(0, "x", 1))
	b.log(msg(0, "x", 10))
	c.log(msg(0, "x", 100))
	b.round()
	a.round()
	c.round()
	a.round()
	if got := a.tokens(); got["b"] != 10 || got["c"] != 100 {
		t.Fatalf("a has %v", got)
	}
	if got := c.tokens(); got["a"] != 1 || got["b"] != 10 {
		t.Fatalf("c has %v", got)
	}

	// with b off, a and c reach each other
	b.close()
	c.log(msg(0, "x", 500))
	c.round()
	if got := a.tokens(); got["c"] != 500 {
		t.Errorf("without b, a has %v", got)
	}
	b.round()

	// a removes c: it is out for b too, and c can no longer read
	a.remove(c.id())
	a.round()
	if a.has(c.id()) || b.has(c.id()) {
		t.Error("c was removed and is still there")
	}
	if got := b.removed(); len(got) != 1 || got[0].Key != c.id() {
		t.Errorf("b is to unlink %v", got)
	}
	a.log(msg(0, "x", 7777))
	a.round()
	c.round()
	if got := c.tokens(); got["a"] == 7777 || !c.denied[b.id()] {
		t.Errorf("c was removed and reads %v", got)
	}

	// a new link lets it back in
	pair(b, c, time.Now().Add(time.Second))
	b.round()
	c.round()
	a.round()
	if got := a.tokens(); got["c"] != 500 {
		t.Errorf("after a new link a has %v", got)
	}
}

func TestGroupLeave(t *testing.T) {
	a, b := newNode(t, "a"), newNode(t, "b")
	pair(a, b, time.Now().Add(-time.Hour))
	a.round()
	b.round()
	if !a.has(b.id()) {
		t.Fatal("not linked")
	}
	b.leave()
	if a.has(b.id()) || b.has(a.id()) || len(a.removed()) != 1 {
		t.Error("b left and is still there")
	}
}

// A device without a link, or that only claims another's key, gets nothing.
func TestGroupStrangers(t *testing.T) {
	a, b, x := newNode(t, "a"), newNode(t, "b"), newNode(t, "x")
	pair(a, b, time.Now().Add(-time.Hour))
	a.log(msg(0, "x", 1))
	a.round()
	addr := a.ownAddrs()

	x.link(groupLink{Key: a.id(), At: 1, Host: a.me.Host, Port: a.me.Port})
	x.round()
	if len(x.members) != 0 || !x.denied[a.id()] {
		t.Error("a stranger was let in")
	}
	x.key = b.id() // b's key, x's private one
	if _, err := x.connect(a.id(), addr); err == nil {
		t.Error("a claimed key was believed")
	}
	if err := b.refreshSelf(); err != nil {
		t.Fatal(err)
	}
	if _, err := b.connect(x.id(), addr); err == nil {
		t.Error("a was believed to be x")
	}
	if c, err := b.connect(a.id(), addr); err != nil {
		t.Errorf("b was not let in: %v", err)
	} else {
		c.Close()
	}
}

func TestGroupCleansInput(t *testing.T) {
	a, b := newNode(t, "a"), newNode(t, "b‮")
	pair(a, b, time.Now().Add(-time.Hour))
	bad := msg(0, "m‮odel\n", -5)
	bad.Cost = -1
	b.log(bad)
	a.round()
	b.round()
	d := a.devices(time.Now())
	if len(d) != 1 || d[0].Name != "b" || d[0].Messages[0].ModelID != "model" || d[0].Messages[0].Input != 0 || d[0].Messages[0].Cost != 0 {
		t.Errorf("%+v", d)
	}
	if got := groupPorts(65534); got[0] != 65535 || got[1] != 65532 {
		t.Errorf("ports %v", got)
	}
}

// Members get the whole log; an old Wren, which would refuse it, the newest.
func TestGroupLongLog(t *testing.T) {
	a, b := newNode(t, "a"), newNode(t, "b")
	pair(a, b, time.Now().Add(-time.Hour))
	var msgs []WindowMessage
	for i := range oldMaxHours + 100 {
		msgs = append(msgs, msg(time.Duration(i)*time.Hour, "x", 1))
	}
	a.log(msgs...)
	a.round()
	b.round()
	if got := b.tokens(); got["a"] != int64(len(msgs)) {
		t.Errorf("b has %v of %d", got, len(msgs))
	}
	d := a.digest(true)
	old := d.forOld()
	for _, m := range old.Members {
		if m.Key != a.id() {
			continue
		}
		if _, ok := m.Hours[msgs[0].Timestamp/hourMs]; len(m.Hours) != oldMaxHours || !ok {
			t.Errorf("an old device is offered %d hours, the newest %v", len(m.Hours), ok)
		}
	}
	for _, m := range d.Members {
		if m.Key == a.id() && len(m.Hours) != len(msgs) {
			t.Errorf("the digest itself lost hours: %d", len(m.Hours))
		}
	}
}
