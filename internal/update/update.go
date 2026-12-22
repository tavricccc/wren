// Package update finds newer releases of Wren on GitHub, downloads their
// installer and runs it. It follows the updater of Featherkey.
package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const source = "https://api.github.com/repos/tavricccc/wren/releases/latest"

// State is how far an update has come.
type State int

const (
	Idle        State = iota
	Checking          // asking GitHub
	UpToDate          // this is the newest
	Available         // Status.Version can be downloaded
	Downloading       // Status.Progress says how far
	Installing        // the installer waits for Wren to quit
	Failed            // Status.Err says why
)

// Status is what the settings page shows.
type Status struct {
	State    State
	Version  string // the newer release, once one was found
	Page     string // its page, with the notes
	Progress float64
	Err      string
}

// Busy reports whether something is under way.
func (s Status) Busy() bool {
	return s.State == Checking || s.State == Downloading || s.State == Installing
}

type release struct {
	version, page, installer, sha256 string
	size                             int64
}

// Service checks and downloads one thing at a time.
type Service struct {
	current, dir string
	onChange     func(Status) // from any goroutine
	http         *http.Client

	mu     sync.Mutex
	status Status
	latest *release
}

// New is an updater of version current that downloads into dir, which it
// empties: what is there was installed or given up.
func New(current, dir string, onChange func(Status)) *Service {
	_ = os.RemoveAll(dir)
	return &Service{current: current, dir: dir, onChange: onChange, http: &http.Client{
		Timeout: 10 * time.Minute,
		CheckRedirect: func(r *http.Request, via []*http.Request) error {
			if len(via) > 5 {
				return errors.New("too many redirects")
			}
			return trusted(r.URL)
		},
	}}
}

func (s *Service) set(f func(*Status)) {
	s.mu.Lock()
	f(&s.status)
	st := s.status
	s.mu.Unlock()
	s.onChange(st)
}

// begin moves to a busy state, unless something is under way.
func (s *Service) begin(to State) bool {
	s.mu.Lock()
	if s.status.Busy() {
		s.mu.Unlock()
		return false
	}
	s.status.State, s.status.Err, s.status.Progress = to, "", 0
	st := s.status
	s.mu.Unlock()
	s.onChange(st)
	return true
}

func (s *Service) fail(msg string) {
	s.set(func(st *Status) { st.State, st.Err = Failed, msg })
}

// Check looks for a newer release. It blocks, and returns the version of
// one, or "".
func (s *Service) Check() string {
	if !s.begin(Checking) {
		return ""
	}
	r, err := s.fetchLatest()
	if err != nil {
		s.fail("無法檢查更新，稍後再試")
		return ""
	}
	if !newer(r.version, s.current) {
		s.mu.Lock()
		s.latest = nil
		s.mu.Unlock()
		s.set(func(st *Status) { *st = Status{State: UpToDate} })
		return ""
	}
	s.mu.Lock()
	s.latest = r
	s.mu.Unlock()
	s.set(func(st *Status) { *st = Status{State: Available, Version: r.version, Page: r.page} })
	return r.version
}

// Install downloads the release found and has its installer run once Wren
// has quit. It blocks, and reports whether Wren should quit now.
func (s *Service) Install() bool {
	s.mu.Lock()
	r := s.latest
	s.mu.Unlock()
	if r == nil || !s.begin(Downloading) {
		return false
	}
	setup, err := s.download(r)
	if err != nil {
		s.fail("下載失敗，稍後再試")
		return false
	}
	s.set(func(st *Status) { st.State = Installing })
	if err := runAfterExit(setup); err != nil {
		s.fail("無法開啟安裝程式")
		return false
	}
	return true
}

func trusted(u *url.URL) error {
	h := u.Hostname()
	if u.Scheme == "https" && (h == "github.com" || h == "api.github.com" || strings.HasSuffix(h, ".githubusercontent.com")) {
		return nil
	}
	return fmt.Errorf("unexpected address %s", u.Redacted())
}

func (s *Service) get(ctx context.Context, addr string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, addr, nil)
	if err != nil {
		return nil, err
	}
	if err := trusted(req.URL); err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Wren/"+s.current)
	res, err := s.http.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		res.Body.Close()
		return nil, errors.New(res.Status)
	}
	return res, nil
}

func (s *Service) fetchLatest() (*release, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	res, err := s.get(ctx, source)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	return parseRelease(io.LimitReader(res.Body, 4<<20))
}

func parseRelease(body io.Reader) (*release, error) {
	var j struct {
		Tag    string `json:"tag_name"`
		Page   string `json:"html_url"`
		Assets []struct {
			Name   string `json:"name"`
			URL    string `json:"browser_download_url"`
			Size   int64  `json:"size"`
			Digest string `json:"digest"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(body).Decode(&j); err != nil {
		return nil, err
	}
	r := &release{version: strings.TrimPrefix(j.Tag, "v"), page: j.Page}
	name := "wren-setup-" + r.version + "-amd64.exe"
	for _, a := range j.Assets {
		if sum, ok := strings.CutPrefix(a.Digest, "sha256:"); ok && a.Name == name {
			r.installer, r.size, r.sha256 = a.URL, a.Size, sum
			return r, nil
		}
	}
	return nil, fmt.Errorf("release %s has no %s with a checksum", j.Tag, name)
}

// download fetches the installer and checks it against the release.
func (s *Service) download(r *release) (string, error) {
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return "", err
	}
	res, err := s.get(context.Background(), r.installer)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	path := filepath.Join(s.dir, "wren-setup.exe")
	f, err := os.Create(path)
	if err != nil {
		return "", err
	}
	sum := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, sum, &progress{s: s, size: r.size}), io.LimitReader(res.Body, r.size+1))
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil && (n != r.size || !strings.EqualFold(hex.EncodeToString(sum.Sum(nil)), r.sha256)) {
		err = errors.New("the installer does not match its checksum")
	}
	if err != nil {
		_ = os.Remove(path)
		return "", err
	}
	return path, nil
}

// progress publishes each percent written.
type progress struct {
	s       *Service
	n, size int64
	shown   int64
}

func (p *progress) Write(b []byte) (int, error) {
	p.n += int64(len(b))
	if pct := p.n * 100 / max(p.size, 1); pct != p.shown {
		p.shown = pct
		p.s.set(func(st *Status) { st.Progress = float64(pct) / 100 })
	}
	return len(b), nil
}

// newer reports whether version a, as in 1.2.3, comes after b.
func newer(a, b string) bool {
	x, okA := numbers(a)
	y, okB := numbers(b)
	if !okA || !okB {
		return false
	}
	for i := range x {
		if x[i] != y[i] {
			return x[i] > y[i]
		}
	}
	return false
}

func numbers(v string) (out [3]int, ok bool) {
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return out, false
		}
		out[i] = n
	}
	return out, true
}
