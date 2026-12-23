package usage

import (
	"compress/gzip"
	"context"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"
)

// The group's connection: TLS 1.3 between certificates nobody vouches for,
// over which each end then proves it holds its identity key. The proof is
// keyed with what only the two keys' holders can compute, and covers the TLS
// session, so someone in between, who has two sessions, cannot pass it on.

const (
	groupDialTimeout  = 4 * time.Second
	groupHelloTimeout = 10 * time.Second
	groupTimeout      = 90 * time.Second
	groupVersion      = 1

	helloLimit  = 4 << 10
	packedLimit = 64 << 20  // a frame as sent
	frameLimit  = 256 << 20 // and unpacked
)

var errGroupDenied = errors.New("not in its group")

type groupHello struct {
	Version int    `json:"v"`
	Key     string `json:"key,omitempty"`
	Proof   []byte `json:"proof,omitempty"`
	Denied  bool   `json:"denied,omitempty"`
	AllTime bool   `json:"allTime,omitempty"` // takes logs of any length, see oldMaxHours
}

var groupTLS = sync.OnceValues(func() (*tls.Config, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), NotAfter: time.Now().AddDate(20, 0, 0)}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, key.Public(), key)
	if err != nil {
		return nil, err
	}
	return &tls.Config{
		MinVersion:             tls.VersionTLS13,
		Certificates:           []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}},
		InsecureSkipVerify:     true, // the proofs tell who it is
		SessionTicketsDisabled: true,
	}, nil
})

// groupProof is what role, one of the ends, sends to prove its key.
func groupProof(conn *tls.Conn, private *ecdh.PrivateKey, other, role, client, server string) ([]byte, error) {
	b, err := hex.DecodeString(other)
	if err != nil {
		return nil, err
	}
	pub, err := ecdh.X25519().NewPublicKey(b)
	if err != nil {
		return nil, err
	}
	secret, err := private.ECDH(pub)
	if err != nil {
		return nil, err
	}
	st := conn.ConnectionState()
	session, err := st.ExportKeyingMaterial("EXPORTER-wren-group-v1", nil, 32)
	if err != nil {
		return nil, err
	}
	key, err := hkdf.Key(sha256.New, secret, session, "wren group v1", 32)
	if err != nil {
		return nil, err
	}
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(role + "|" + client + "|" + server))
	return mac.Sum(nil), nil
}

// groupConn is a connection to a proven member.
type groupConn struct {
	*tls.Conn
	allTime bool // from its hello
}

type frameBuffer []byte

func (f *frameBuffer) Write(p []byte) (int, error) { *f = append(*f, p...); return len(p), nil }

// A frame is its length and gzipped JSON.
func writeFrame(w io.Writer, v any) error {
	buf := make(frameBuffer, 4)
	z := gzip.NewWriter(&buf)
	if err := json.NewEncoder(z).Encode(v); err != nil {
		return err
	}
	if err := z.Close(); err != nil {
		return err
	}
	if len(buf)-4 > packedLimit {
		return errors.New("too much to send")
	}
	binary.BigEndian.PutUint32(buf, uint32(len(buf)-4))
	_, err := w.Write(buf)
	return err
}

func readFrame[T any](r io.Reader, packed, limit int64) (T, error) {
	var v T
	var head [4]byte
	if _, err := io.ReadFull(r, head[:]); err != nil {
		return v, err
	}
	n := int64(binary.BigEndian.Uint32(head[:]))
	if n > packed {
		return v, errors.New("frame too large")
	}
	body := io.LimitReader(r, n)
	z, err := gzip.NewReader(body)
	if err != nil {
		return v, err
	}
	if err := json.NewDecoder(io.LimitReader(z, limit)).Decode(&v); err != nil {
		return v, err
	}
	_, err = io.Copy(io.Discard, body) // to the next frame
	return v, err
}

// listen takes connections on the address the engine listens on.
func (g *group) listen() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.ln != nil && g.lnHost == g.self.Host && g.lnPort == g.self.Port {
		return
	}
	if g.ln != nil {
		_ = g.ln.Close()
		g.ln = nil
	}
	if g.self.Host == "" || g.self.Port == 0 {
		return
	}
	var err error
	for _, p := range groupPorts(g.self.Port) {
		var ln net.Listener
		if ln, err = net.Listen("tcp", net.JoinHostPort(g.self.Host, strconv.Itoa(p))); err == nil {
			g.ln, g.lnHost, g.lnPort = ln, g.self.Host, g.self.Port
			go g.serve(ln)
			return
		}
	}
	g.logf("listen: %v", err)
}

func (g *group) close() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.ln != nil {
		_ = g.ln.Close()
		g.ln = nil
	}
}

func (g *group) serve(ln net.Listener) {
	for {
		c, err := ln.Accept()
		if errors.Is(err, net.ErrClosed) {
			return
		}
		if err != nil {
			time.Sleep(time.Second)
			continue
		}
		select {
		case g.conns <- struct{}{}:
			go func() {
				defer func() { <-g.conns }()
				defer c.Close()
				if err := g.answer(c); err != nil && !errors.Is(err, errGroupDenied) {
					g.logf("a device's connection: %v", err)
				}
			}()
		default:
			_ = c.Close()
		}
	}
}

// answer is the side that was connected to.
func (g *group) answer(raw net.Conn) error {
	cfg, err := groupTLS()
	if err != nil {
		return err
	}
	_ = raw.SetDeadline(time.Now().Add(groupHelloTimeout))
	c := tls.Server(raw, cfg)
	if c.Handshake() != nil {
		return nil // anything may knock on a port
	}
	hello, err := readFrame[groupHello](c, helloLimit, helloLimit)
	if err != nil {
		return nil
	}
	if err := g.refreshSelf(); err != nil { // a link may be new
		return err
	}
	g.mu.Lock()
	private, key := g.self.Private, g.key
	g.mu.Unlock()
	if hello.Version != groupVersion || !validKey(hello.Key) || hello.Key == key || !g.isTrusted(hello.Key) {
		_ = writeFrame(c, groupHello{Version: groupVersion, Denied: true})
		return errGroupDenied
	}
	want, err := groupProof(c, private, hello.Key, "client", hello.Key, key)
	if err != nil {
		return err
	}
	if !hmac.Equal(want, hello.Proof) {
		return errors.New("wrong proof")
	}
	mine, err := groupProof(c, private, hello.Key, "server", hello.Key, key)
	if err != nil {
		return err
	}
	_ = raw.SetDeadline(time.Now().Add(groupTimeout))
	if err := writeFrame(c, groupHello{Version: groupVersion, Proof: mine, AllTime: true}); err != nil {
		return err
	}

	theirs, err := readFrame[groupDigest](c, packedLimit, frameLimit)
	if err != nil {
		return err
	}
	if err := g.refreshOwn(logAge(theirs.Live)); err != nil {
		g.logf("read log: %v", err) // the others' can still be passed on
	}
	g.mu.Lock()
	digest := g.digest(false)
	g.mu.Unlock()
	sent := &digest
	if !hello.AllTime {
		sent = digest.forOld()
	}
	if err := writeFrame(c, sent); err != nil {
		return err
	}
	asked, err := readFrame[groupWant](c, packedLimit, frameLimit)
	if err != nil {
		return err
	}
	if err := writeFrame(c, g.wants(&theirs)); err != nil {
		return err
	}
	if err := writeFrame(c, digest.parts(asked)); err != nil {
		return err
	}
	parts, err := readFrame[groupParts](c, packedLimit, frameLimit)
	if err != nil {
		return err
	}
	g.take(&theirs, parts)
	g.changed()
	return writeFrame(c, true) // taken: the other end may go
}

// exchange connects to a device at whichever address answers as it, and
// brings both up to date.
func (g *group) exchange(key string, addrs []string, digest *groupDigest) error {
	c, err := g.connect(key, addrs)
	if err != nil {
		return err
	}
	defer c.Close()
	if !c.allTime {
		digest = digest.forOld()
	}
	_ = c.SetDeadline(time.Now().Add(groupTimeout))
	if err := writeFrame(c, digest); err != nil {
		return err
	}
	theirs, err := readFrame[groupDigest](c, packedLimit, frameLimit)
	if err != nil {
		return err
	}
	if err := writeFrame(c, g.wants(&theirs)); err != nil {
		return err
	}
	asked, err := readFrame[groupWant](c, packedLimit, frameLimit)
	if err != nil {
		return err
	}
	parts, err := readFrame[groupParts](c, packedLimit, frameLimit)
	if err != nil {
		return err
	}
	g.take(&theirs, parts)
	if err := writeFrame(c, digest.parts(asked)); err != nil {
		return err
	}
	_, err = readFrame[bool](c, helloLimit, helloLimit)
	return err
}

// connect tries all addresses at once and keeps the first connection whose
// other end proves to be the device.
func (g *group) connect(key string, addrs []string) (*groupConn, error) {
	type result struct {
		c   *groupConn
		err error
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	results := make(chan result)
	for _, a := range addrs {
		go func() {
			c, err := g.connectTo(key, a)
			select {
			case results <- result{c, err}:
			case <-ctx.Done():
				if c != nil {
					_ = c.Close()
				}
			}
		}()
	}
	err := errors.New("no address")
	for range addrs {
		r := <-results
		if r.err == nil {
			return r.c, nil
		}
		if !errors.Is(err, errGroupDenied) {
			err = r.err
		}
	}
	return nil, err
}

func (g *group) connectTo(key, addr string) (*groupConn, error) {
	cfg, err := groupTLS()
	if err != nil {
		return nil, err
	}
	raw, err := net.DialTimeout("tcp", addr, groupDialTimeout)
	if err != nil {
		return nil, err
	}
	_ = raw.SetDeadline(time.Now().Add(groupHelloTimeout))
	c := tls.Client(raw, cfg)
	hello, err := g.introduce(c, key)
	if err != nil {
		_ = raw.Close()
		return nil, err
	}
	return &groupConn{Conn: c, allTime: hello.AllTime}, nil
}

// introduce proves both ends to each other and returns the other's hello.
func (g *group) introduce(c *tls.Conn, key string) (groupHello, error) {
	if err := c.Handshake(); err != nil {
		return groupHello{}, err
	}
	g.mu.Lock()
	private, self := g.self.Private, g.key
	g.mu.Unlock()
	mine, err := groupProof(c, private, key, "client", self, key)
	if err != nil {
		return groupHello{}, err
	}
	if err := writeFrame(c, groupHello{Version: groupVersion, Key: self, Proof: mine, AllTime: true}); err != nil {
		return groupHello{}, err
	}
	hello, err := readFrame[groupHello](c, helloLimit, helloLimit)
	if err != nil {
		return groupHello{}, err
	}
	if hello.Denied {
		return hello, errGroupDenied
	}
	want, err := groupProof(c, private, key, "server", self, key)
	if err != nil {
		return groupHello{}, err
	}
	if !hmac.Equal(want, hello.Proof) {
		return hello, errors.New("another device answered")
	}
	return hello, nil
}

// groupFile is the group between runs, so a device that is off still counts.
type groupFile struct {
	Key     string             `json:"key"`
	LastRev int64              `json:"lastRev"`
	Tombs   map[string]int64   `json:"tombs"`
	Members map[string]*member `json:"members"`
}

// load reads the file back; under mu.
func (g *group) load() {
	if g.file == "" {
		return
	}
	v, err := readGroupFile(g.file)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			g.logf("load: %v", err)
		}
		return
	}
	if v.Key != g.key {
		return
	}
	g.lastRev = v.LastRev
	maps.Copy(g.tombs, v.Tombs)
	for k, m := range v.Members {
		if m != nil && m.Key == k && validKey(k) {
			m.flatten()
			g.members[k] = m
		}
	}
}

func readGroupFile(path string) (groupFile, error) {
	var v groupFile
	f, err := os.Open(path)
	if err != nil {
		return v, err
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		return v, err
	}
	return v, json.NewDecoder(z).Decode(&v)
}

// save writes the group down when it changed, at once or every so often.
func (g *group) save(now bool) {
	g.mu.Lock()
	if g.file == "" || !g.dirty || !now && time.Since(g.savedAt) < groupSaveEvery {
		g.mu.Unlock()
		return
	}
	v := groupFile{Key: g.key, LastRev: g.lastRev, Tombs: maps.Clone(g.tombs), Members: maps.Clone(g.members)}
	g.dirty, g.savedAt = false, time.Now()
	g.mu.Unlock()
	if err := writeGroupFile(g.file, v); err != nil {
		g.logf("save: %v", err)
	}
}

func writeGroupFile(path string, v groupFile) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	z := gzip.NewWriter(f)
	err = errors.Join(json.NewEncoder(z).Encode(v), z.Close(), f.Close())
	if err == nil {
		err = os.Rename(f.Name(), path)
	}
	if err != nil {
		_ = os.Remove(f.Name())
	}
	return err
}
