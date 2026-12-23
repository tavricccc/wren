package usage

import (
	"cmp"
	"crypto/ecdh"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"maps"
	"math"
	"net"
	"slices"
	"strconv"
	"sync"
	"time"
)

// A device group: every member holds the message log of every other, so each
// shows the sum of all. The members are the devices linked through the
// engine, and those linked to them. A link is enough for both directions:
// its two ends know each other's identity key, and prove theirs on a
// connection of Wren's own (groupwire.go), beside the engine's, which has
// only reports of totals. Members pass on what they hold, so two of them
// need not reach each other.

const (
	groupLiveAge    = 15 * time.Second // how old the own log may be while someone looks
	groupIdleAge    = 5 * time.Minute  // and while nobody does
	groupOfflineAge = groupIdleAge + 2*time.Minute
	groupSaveEvery  = 5 * time.Minute
	maxMembers      = 32
	maxHours        = 24 * 366 * 10 // of a member's log
	oldMaxHours     = 24 * 40       // what Wren up to 0.5.0 takes: it ignores a member with more
	hourMs          = int64(time.Hour / time.Millisecond)
)

// groupLink is a pairing made through the engine, seen from this PC.
type groupLink struct {
	Key  string // the other device's public key, 64 hex digits
	At   int64  // when it was made, ms
	Host string // where its engine listens, "" when it was the one to connect
	Port int

	Grant string // the engine's id of the access given to it, if this is one
}

// groupSelf is what this PC is in the group.
type groupSelf struct {
	Private *ecdh.PrivateKey
	Name    string
	Host    string // the address to listen on, "" for none
	Port    int    // the engine's port there
	Links   []groupLink
}

// groupHour is the messages of one hour. Hash is its maker's, and only
// compared.
type groupHour struct {
	Hash string          `json:"hash"`
	Msgs []WindowMessage `json:"msgs"`
}

// member is a device of the group. It is never changed once made.
type member struct {
	Key   string              `json:"key"`
	Name  string              `json:"name"`
	Addrs []string            `json:"addrs"`
	Rev   int64               `json:"rev"`  // grows with each version
	AsOf  int64               `json:"asOf"` // when its log was read, ms by its clock
	Links map[string]int64    `json:"links"`
	Hours map[int64]groupHour `json:"hours"` // by hours since 1970
	Got   int64               `json:"got"`   // when this version came, ms by this PC's clock

	msgs []WindowMessage // all of Hours
}

func (m *member) flatten() {
	n := 0
	for _, h := range m.Hours {
		n += len(h.Msgs)
	}
	m.msgs = make([]WindowMessage, 0, n)
	for _, k := range slices.Sorted(maps.Keys(m.Hours)) {
		m.msgs = append(m.msgs, m.Hours[k].Msgs...)
	}
}

type group struct {
	source  func() (groupSelf, error)       // reads who this PC is and its links
	scan    func() ([]WindowMessage, error) // reads its log
	changed func()                          // the other members' usage changed
	file    string                          // keeps the members between runs, "" for nowhere

	syncMu sync.Mutex // one round at a time
	scanMu sync.Mutex

	mu      sync.Mutex
	self    groupSelf
	key     string // self's public key
	own     *member
	lastRev int64
	members map[string]*member // the others
	tombs   map[string]int64   // when a device was removed: links made before are void
	denied  map[string]bool    // the device no longer knows this PC
	ln      net.Listener
	lnHost  string
	lnPort  int // the engine's port ln was chosen for
	savedAt time.Time
	dirty   bool
	conns   chan struct{}
}

func newGroup(source func() (groupSelf, error), scan func() ([]WindowMessage, error), file string, changed func()) *group {
	return &group{
		source: source, scan: scan, file: file, changed: changed,
		members: map[string]*member{}, tombs: map[string]int64{}, denied: map[string]bool{},
		conns: make(chan struct{}, 16),
	}
}

func (g *group) logf(format string, args ...any) { log.Printf("usage: group: "+format, args...) }

// groupPorts are where a device whose engine listens on port takes group
// connections: the first of them that was free.
func groupPorts(port int) []int {
	var out []int
	for i := 1; i <= 8; i++ {
		p := port + i
		if p > 65535 {
			p = port - i
		}
		out = append(out, p)
	}
	return out
}

// refreshSelf reads who this PC is and its links.
func (g *group) refreshSelf() error {
	self, err := g.source()
	if err != nil {
		return err
	}
	if self.Private == nil {
		return errors.New("no identity")
	}
	key := hex.EncodeToString(self.Private.PublicKey().Bytes())
	g.mu.Lock()
	defer g.mu.Unlock()
	first := g.key != key
	if first {
		g.key, g.own, g.lastRev = key, nil, 0
		g.members, g.tombs = map[string]*member{}, map[string]int64{}
	}
	g.self = self
	if first {
		g.load()
	}
	return nil
}

// refreshOwn reads the own log again unless it was within maxAge.
func (g *group) refreshOwn(maxAge time.Duration) error {
	g.scanMu.Lock()
	defer g.scanMu.Unlock()
	g.mu.Lock()
	fresh := g.own != nil && g.own.Rev >= g.lastRev && time.Since(time.UnixMilli(g.own.AsOf)).Abs() < maxAge &&
		maps.Equal(g.own.Links, g.ownLinks()) && g.own.Name == g.self.Name && slices.Equal(g.own.Addrs, g.ownAddrs())
	g.mu.Unlock()
	if fresh {
		return nil
	}
	at := time.Now().UnixMilli()
	msgs, err := g.scan()
	if err != nil {
		return err
	}
	hours := hoursOf(msgs)
	g.mu.Lock()
	defer g.mu.Unlock()
	g.lastRev = max(g.lastRev+1, at)
	g.own = &member{
		Key: g.key, Name: g.self.Name, Addrs: g.ownAddrs(), Rev: g.lastRev, AsOf: at,
		Links: g.ownLinks(), Hours: hours, Got: at,
	}
	return nil
}

// hoursOf splits messages by hour, in an order that depends on them alone.
func hoursOf(msgs []WindowMessage) map[int64]groupHour {
	by := map[int64][]WindowMessage{}
	for _, m := range msgs {
		if m.Timestamp <= 0 || m.Rollup {
			continue
		}
		if math.IsNaN(m.Cost) || math.IsInf(m.Cost, 0) {
			m.Cost = 0
		}
		by[m.Timestamp/hourMs] = append(by[m.Timestamp/hourMs], m)
	}
	out := make(map[int64]groupHour, len(by))
	for h, ms := range by {
		slices.SortFunc(ms, func(a, b WindowMessage) int {
			return cmp.Or(cmp.Compare(a.Timestamp, b.Timestamp), cmp.Compare(a.Client, b.Client),
				cmp.Compare(a.ProviderID, b.ProviderID), cmp.Compare(a.ModelID, b.ModelID),
				cmp.Compare(a.Input, b.Input), cmp.Compare(a.Output, b.Output),
				cmp.Compare(a.CacheRead, b.CacheRead), cmp.Compare(a.CacheWrite, b.CacheWrite),
				cmp.Compare(a.Reasoning, b.Reasoning), cmp.Compare(a.Cost, b.Cost))
		})
		b, err := json.Marshal(ms)
		if err != nil {
			continue // cannot be: the costs are finite
		}
		sum := sha256.Sum256(b)
		out[h] = groupHour{Hash: hex.EncodeToString(sum[:12]), Msgs: ms}
	}
	return out
}

// ownLinks are this PC's links that no removal has ended; under mu.
func (g *group) ownLinks() map[string]int64 {
	out := map[string]int64{}
	for _, l := range g.self.Links {
		if l.Key != g.key && l.At > g.tombs[l.Key] && l.At > g.tombs[g.key] {
			out[l.Key] = max(out[l.Key], l.At)
		}
	}
	return out
}

// ownAddrs is where this PC takes group connections; under mu.
func (g *group) ownAddrs() []string {
	if g.ln == nil {
		return nil
	}
	return []string{g.ln.Addr().String()}
}

// trusted are the other devices of the group, given members' links: those
// this PC is linked to, those they are linked to, and so on; under mu.
func (g *group) trusted(members map[string]map[string]int64, tombs map[string]int64) map[string]bool {
	out := map[string]bool{}
	var visit func(from string, links map[string]int64)
	visit = func(from string, links map[string]int64) {
		for to, at := range links {
			if to == g.key || out[to] || len(out) >= maxMembers || at <= tombs[to] || at <= tombs[from] {
				continue
			}
			out[to] = true
			visit(to, members[to])
		}
	}
	visit(g.key, g.ownLinks())
	return out
}

func (g *group) memberLinks() map[string]map[string]int64 {
	out := map[string]map[string]int64{}
	for k, m := range g.members {
		out[k] = m.Links
	}
	return out
}

// isTrusted reports whether the device may connect.
func (g *group) isTrusted(key string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.trusted(g.memberLinks(), g.tombs)[key]
}

// has reports whether the device's messages are held.
func (g *group) has(key string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.members[key] != nil
}

// prune drops the members that are no longer in the group; under mu.
func (g *group) prune() {
	ok := g.trusted(g.memberLinks(), g.tombs)
	for k := range g.members {
		if !ok[k] {
			delete(g.members, k)
			g.dirty = true
		}
	}
}

// removed lists the links a removal has ended, for the engine to end too.
func (g *group) removed() []groupLink {
	g.mu.Lock()
	defer g.mu.Unlock()
	var out []groupLink
	for _, l := range g.self.Links {
		if l.At <= g.tombs[l.Key] || l.At <= g.tombs[g.key] {
			out = append(out, l)
		}
	}
	return out
}

// bury voids every link of the device made until now; under mu.
func (g *group) bury(key string) {
	at := time.Now().UnixMilli()
	for _, l := range g.self.Links { // a link may bear the clock of another device
		if l.Key == key || key == g.key {
			at = max(at, l.At)
		}
	}
	for _, m := range g.members {
		at = max(at, m.Links[key])
	}
	g.tombs[key] = max(g.tombs[key], at)
	g.dirty = true
}

// remove takes a device out of the group, for every member.
func (g *group) remove(key string) {
	g.mu.Lock()
	g.bury(key)
	g.prune()
	g.mu.Unlock()
}

// leave takes this PC out of the group, telling the members it can reach.
func (g *group) leave() {
	g.syncMu.Lock()
	defer g.syncMu.Unlock()
	if err := g.refreshSelf(); err != nil {
		g.logf("leave: %v", err)
		return
	}
	g.mu.Lock()
	targets := g.targets()
	digest := g.digest(false)
	g.bury(g.key)
	digest.Tombs = maps.Clone(g.tombs)
	g.mu.Unlock()
	g.eachTarget(targets, func(key string, addrs []string) { _ = g.exchange(key, addrs, &digest) })
	g.mu.Lock()
	g.prune()
	g.mu.Unlock()
	g.close()
	g.save(true)
}

// targets are where each device of the group may be reached; under mu.
func (g *group) targets() map[string][]string {
	out := map[string][]string{}
	for key := range g.trusted(g.memberLinks(), g.tombs) {
		var addrs []string
		add := func(a string) {
			if !slices.Contains(addrs, a) {
				addrs = append(addrs, a)
			}
		}
		if m := g.members[key]; m != nil {
			for _, a := range m.Addrs {
				add(a)
			}
		}
		for _, l := range g.self.Links {
			if l.Key == key && l.Host != "" {
				for _, p := range groupPorts(l.Port) {
					add(net.JoinHostPort(l.Host, strconv.Itoa(p)))
				}
			}
		}
		if len(addrs) > 0 {
			out[key] = addrs
		}
	}
	return out
}

func (g *group) eachTarget(targets map[string][]string, f func(key string, addrs []string)) {
	var wg sync.WaitGroup
	for key, addrs := range targets {
		wg.Go(func() { f(key, addrs) })
	}
	wg.Wait()
}

// sync brings this PC and every member it can reach up to date. live asks
// them for logs as new as someone watching wants.
func (g *group) sync(live bool) error {
	g.syncMu.Lock()
	defer g.syncMu.Unlock()
	if err := g.refreshSelf(); err != nil {
		return err
	}
	g.listen()
	g.mu.Lock()
	g.prune()
	g.mu.Unlock()
	if err := g.refreshOwn(logAge(live)); err != nil {
		g.logf("read log: %v", err) // the others' still count
	}
	g.mu.Lock()
	targets := g.targets()
	digest := g.digest(live)
	g.mu.Unlock()
	g.eachTarget(targets, func(key string, addrs []string) {
		err := g.exchange(key, addrs, &digest)
		g.mu.Lock()
		g.denied[key] = errors.Is(err, errGroupDenied)
		g.mu.Unlock()
	})
	g.save(false)
	g.changed()
	return nil
}

func logAge(live bool) time.Duration {
	if live {
		return groupLiveAge
	}
	return groupIdleAge
}

// groupDigest is what a device holds: each member's version, with the hash
// of every hour instead of its messages.
type groupDigest struct {
	Live    bool             `json:"live"`
	Members []memberDigest   `json:"members"`
	Tombs   map[string]int64 `json:"tombs"`

	held map[string]*member // to answer from, whatever changes meanwhile
}

type memberDigest struct {
	Key   string           `json:"key"`
	Name  string           `json:"name"`
	Addrs []string         `json:"addrs"`
	Rev   int64            `json:"rev"`
	AsOf  int64            `json:"asOf"`
	Links map[string]int64 `json:"links"`
	Hours map[int64]string `json:"hours"`
}

// groupWant asks for hours by member; groupParts is the answer.
type (
	groupWant  map[string][]int64
	groupParts map[string]map[int64][]WindowMessage
)

// digest is of everything held; under mu.
func (g *group) digest(live bool) groupDigest {
	d := groupDigest{Live: live, Tombs: maps.Clone(g.tombs), held: maps.Clone(g.members)}
	if g.own != nil {
		d.held[g.key] = g.own
	}
	for _, m := range d.held {
		md := memberDigest{Key: m.Key, Name: m.Name, Addrs: m.Addrs, Rev: m.Rev, AsOf: m.AsOf, Links: m.Links, Hours: make(map[int64]string, len(m.Hours))}
		for h, v := range m.Hours {
			md.Hours[h] = v.Hash
		}
		d.Members = append(d.Members, md)
	}
	return d
}

// forOld is the digest with only the newest hours of each member, for a
// device that takes no more.
func (d *groupDigest) forOld() *groupDigest {
	out := *d
	out.Members = slices.Clone(d.Members)
	for i := range out.Members {
		m := &out.Members[i]
		if len(m.Hours) <= oldMaxHours {
			continue
		}
		keys := slices.Sorted(maps.Keys(m.Hours))
		hours := make(map[int64]string, oldMaxHours)
		for _, h := range keys[len(keys)-oldMaxHours:] {
			hours[h] = m.Hours[h]
		}
		m.Hours = hours
	}
	return &out
}

func (d *groupDigest) parts(want groupWant) groupParts {
	out := groupParts{}
	for key, hours := range want {
		m := d.held[key]
		if m == nil {
			continue
		}
		out[key] = map[int64][]WindowMessage{}
		for _, h := range hours {
			if v, ok := m.Hours[h]; ok {
				out[key][h] = v.Msgs
			}
		}
	}
	return out
}

// tombLimit keeps a clock far ahead from voiding links yet to be made.
func tombLimit() int64 { return time.Now().Add(5 * time.Minute).UnixMilli() }

// news are the members of a received digest to take over: newer than what
// is held, and in the group once the digest is believed; under mu.
func (g *group) news(d *groupDigest) []memberDigest {
	tombs := maps.Clone(g.tombs)
	for k, at := range d.Tombs {
		if validKey(k) {
			tombs[k] = max(tombs[k], min(at, tombLimit()))
		}
	}
	links := g.memberLinks()
	var fresh []memberDigest
	for _, m := range d.Members {
		if m.Key == g.key || !validKey(m.Key) || len(m.Hours) > maxHours {
			continue
		}
		if cur := g.members[m.Key]; cur == nil || m.Rev > cur.Rev {
			fresh = append(fresh, m)
			links[m.Key] = m.Links
		}
	}
	ok := g.trusted(links, tombs)
	return slices.DeleteFunc(fresh, func(m memberDigest) bool { return !ok[m.Key] })
}

func validKey(k string) bool {
	b, err := hex.DecodeString(k)
	return err == nil && len(b) == 32 && hex.EncodeToString(b) == k
}

// wants are the hours to ask for, to take over a digest's news.
func (g *group) wants(d *groupDigest) groupWant {
	g.mu.Lock()
	defer g.mu.Unlock()
	out := groupWant{}
	for _, m := range g.news(d) {
		cur := g.members[m.Key]
		for h, hash := range m.Hours {
			if cur == nil || cur.Hours[h].Hash != hash {
				out[m.Key] = append(out[m.Key], h)
			}
		}
	}
	return out
}

// clean makes another device's messages safe to count and show.
func (p groupParts) clean() {
	known := map[string]string{} // also keeps one copy of each name
	text := func(s string) string {
		v, ok := known[s]
		if !ok {
			v = shortText(s)
			known[s] = v
		}
		return v
	}
	for _, hours := range p {
		for h, msgs := range hours {
			msgs = slices.DeleteFunc(msgs, func(m WindowMessage) bool { return m.Timestamp/hourMs != h })
			for i := range msgs {
				m := &msgs[i]
				m.Client, m.ProviderID, m.ModelID = text(m.Client), text(m.ProviderID), text(m.ModelID)
				m.Input, m.Output, m.Reasoning = max(0, m.Input), max(0, m.Output), max(0, m.Reasoning)
				m.CacheRead, m.CacheWrite, m.Cost = max(0, m.CacheRead), max(0, m.CacheWrite), max(0, m.Cost)
			}
			hours[h] = msgs
		}
	}
}

func shortText(s string) string {
	s = plainText(s)
	if r := []rune(s); len(r) > 200 {
		s = string(r[:200])
	}
	return s
}

// take adopts a digest's news, with the hours that were asked for.
func (g *group) take(d *groupDigest, parts groupParts) {
	parts.clean()
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, m := range d.Members {
		// a version of this PC from before it lost its count
		if m.Key == g.key && m.Rev < time.Now().AddDate(1, 0, 0).UnixMilli() {
			g.lastRev = max(g.lastRev, m.Rev)
		}
	}
	for _, m := range g.news(d) {
		cur := g.members[m.Key]
		next := &member{
			Key: m.Key, Name: shortText(m.Name), Addrs: m.Addrs[:min(4, len(m.Addrs))], Rev: m.Rev, AsOf: m.AsOf,
			Links: m.Links, Hours: make(map[int64]groupHour, len(m.Hours)), Got: time.Now().UnixMilli(),
		}
		whole := true
		for h, hash := range m.Hours {
			if cur != nil && cur.Hours[h].Hash == hash {
				next.Hours[h] = cur.Hours[h]
			} else if msgs, ok := parts[m.Key][h]; ok {
				next.Hours[h] = groupHour{hash, msgs}
			} else {
				whole = false
			}
		}
		if whole {
			next.flatten()
			g.members[m.Key] = next
			g.dirty = true
		}
	}
	for k, at := range d.Tombs {
		if at = min(at, tombLimit()); validKey(k) && at > g.tombs[k] {
			g.tombs[k] = at
			g.dirty = true
		}
	}
	g.prune()
}

// devices lists the other members, with their usage.
func (g *group) devices(now time.Time) []Device {
	g.mu.Lock()
	defer g.mu.Unlock()
	var out []Device
	for _, m := range g.members {
		d := Device{Key: m.Key, Name: m.Name, Access: "active", State: "fresh", Group: true, At: time.UnixMilli(m.AsOf), Messages: m.msgs}
		if len(m.Addrs) > 0 {
			d.Address = m.Addrs[0]
		}
		if d.Name == "" {
			d.Name = cmp.Or(d.Address, m.Key[:8])
		}
		if now.Sub(time.UnixMilli(m.Got)) > groupOfflineAge {
			d.State = "offline"
			if g.denied[m.Key] {
				d.State = "left"
			}
		}
		out = append(out, d)
	}
	slices.SortFunc(out, func(a, b Device) int { return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.Key, b.Key)) })
	return out
}
