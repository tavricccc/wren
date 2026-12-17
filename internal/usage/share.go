package usage

import (
	"net"
	"net/netip"
	"os"
	"slices"
	"time"
)

// The sharing half of device links: other devices read this PC's usage
// totals. The engine listens on one address, an invitation lets one device
// ask for access, and the user approves it after comparing codes.

const (
	sharePort      = 47621 // the first tried; the engine remembers the one used
	sharePorts     = 10
	inviteLifetime = 10 * time.Minute
)

// ShareStatus is tb_remote_status.
type ShareStatus struct {
	Running   bool   `json:"running"`
	On        bool   `json:"sharingEnabled"`
	Approved  bool   `json:"scopeApproved"` // what is scanned is what the user allowed
	Listening bool   `json:"listening"`
	Host      string `json:"bindHost"`
	Port      int    `json:"bindPort"`
	Name      string `json:"nodeLabel"`
}

// ShareInvite lets one device ask for access. URL is a secret: never log it.
type ShareInvite struct {
	ID        string `json:"offerId"`
	URL       string `json:"pairUrl"`
	ExpiresAt int64  `json:"expiresAt"` // ms
}

// ShareRequest is a device waiting for approval.
type ShareRequest struct {
	ID   string `json:"pendingId"`
	Code string `json:"sasCode"` // the other device shows it too
}

// ShareGrant is a device that may read this PC's usage.
type ShareGrant struct {
	ID          string `json:"grantId"`
	Fingerprint string `json:"peerFingerprint"`
	CreatedAt   int64  `json:"createdAt"` // ms
	State       string `json:"state"`
}

// ShareAddress is an address other devices can reach this PC at.
type ShareAddress struct {
	IP, Adapter string
	Public      bool // may be reachable from the internet
}

// Share is the state of sharing this PC's usage.
type Share struct {
	ShareStatus
	Busy      bool
	Err       string // to show
	Addresses []ShareAddress
	Invite    ShareInvite
	Requests  []ShareRequest
	Grants    []ShareGrant // the active ones, but for the group's members
}

func mayBePublic(ip netip.Addr) bool {
	return !ip.IsPrivate() && !ip.IsLoopback() && !ip.IsLinkLocalUnicast() &&
		!netip.MustParsePrefix("100.64.0.0/10").Contains(ip) // carrier-grade NAT, as Tailscale's
}

// shareAddresses lists this PC's addresses, the default route's first.
func shareAddresses() []ShareAddress {
	var out []ShareAddress
	ifs, _ := net.Interfaces()
	for _, i := range ifs {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			p, err := netip.ParsePrefix(a.String())
			if ip := p.Addr(); err == nil && ip.Is4() && !ip.IsLinkLocalUnicast() {
				out = append(out, ShareAddress{IP: ip.String(), Adapter: i.Name, Public: mayBePublic(ip)})
			}
		}
	}
	// a UDP "connection" only picks the route; nothing is sent
	if c, err := net.Dial("udp4", "192.0.2.1:9"); err == nil {
		first := c.LocalAddr().(*net.UDPAddr).IP.String()
		_ = c.Close()
		if i := slices.IndexFunc(out, func(a ShareAddress) bool { return a.IP == first }); i > 0 {
			a := out[i]
			out = slices.Insert(slices.Delete(out, i, i+1), 0, a)
		}
	}
	return out
}

// defaultShareIP is the address to listen on before the user chose one:
// the first that is not public.
func defaultShareIP(addrs []ShareAddress) string {
	for _, a := range addrs {
		if !a.Public {
			return a.IP
		}
	}
	return ""
}

// shareOp runs a change to sharing in the background, one at a time, with
// the device store open. Its error text is shown until the next one.
func (s *Service) shareOp(op func() string) {
	s.updateShare(func(sh *Share) { sh.Busy, sh.Err = true, "" })
	go func() {
		s.storeMu.Lock()
		s.devicesOpen = true
		msg := ""
		if err := RemoteStart(); err != nil {
			msg = RemoteErrText(err.Error())
		} else {
			msg = op()
		}
		s.storeMu.Unlock()
		s.readShare()
		s.updateShare(func(sh *Share) { sh.Busy, sh.Err = false, msg })
		s.signalDevices()
	}()
}

func (s *Service) updateShare(f func(*Share)) {
	s.mu.Lock()
	f(&s.snap.Share)
	cp := s.snap
	s.mu.Unlock()
	s.publish(&cp)
}

// SetSharing shares this PC's usage, or stops: that ends the access of every
// device. Turning it on is the user's consent to what the engine scans now.
func (s *Service) SetSharing(on bool) {
	s.shareOp(func() string {
		st, err := RemoteStatus()
		if err != nil {
			return RemoteErrText(err.Error())
		}
		if !on {
			if err := RemoteSetSharing(false); err != nil {
				return "無法停止分享，請再試一次"
			}
			s.updateShare(func(sh *Share) { sh.Invite = ShareInvite{} })
			return ""
		}
		if !st.Listening {
			host := st.Host
			if addrs := shareAddresses(); !slices.ContainsFunc(addrs, func(a ShareAddress) bool { return a.IP == host }) {
				host = defaultShareIP(addrs)
			}
			if host == "" {
				return "找不到可用的網路位址"
			}
			if msg := listenOn(host, st); msg != "" {
				return msg
			}
		}
		if !st.Approved {
			if err := RemoteApproveScope(); err != nil {
				return RemoteErrText(err.Error())
			}
		}
		if st.On {
			return ""
		}
		if err := RemoteSetSharing(true); err != nil {
			if err.Error() == "busy" {
				return "先前的邀請還沒過期，請過幾分鐘再試"
			}
			return RemoteErrText(err.Error())
		}
		return ""
	})
}

// listenOn has the engine listen on host, at its last port or a free one.
func listenOn(host string, st ShareStatus) string {
	name := st.Name
	if name == "" {
		name, _ = os.Hostname()
	}
	var ports []int
	if st.Port >= 1024 {
		ports = append(ports, st.Port)
	}
	for i := range sharePorts {
		ports = append(ports, sharePort+i)
	}
	for _, port := range ports {
		if got, err := RemoteListen(host, port, name); err == nil && got.Host == host {
			return ""
		}
	}
	return "無法在這個位址接受連線"
}

// SetShareAddress moves sharing to another of this PC's addresses.
func (s *Service) SetShareAddress(ip string) {
	s.shareOp(func() string {
		st, err := RemoteStatus()
		if err != nil {
			return RemoteErrText(err.Error())
		}
		// an invitation names the old address
		s.dropInvite()
		return listenOn(ip, st)
	})
}

// CreateInvite makes an invitation, hands it to done, and watches for the
// device that uses it.
func (s *Service) CreateInvite(done func(url string)) {
	s.shareOp(func() string {
		s.dropInvite()
		inv, err := RemoteCreateInvite(int64(inviteLifetime / time.Second))
		if err != nil {
			return "無法建立邀請，請再試一次"
		}
		s.updateShare(func(sh *Share) { sh.Invite = inv })
		done(inv.URL)
		go s.watchInvite(inv)
		return ""
	})
}

// watchInvite looks for requests while the invitation can be used, and for
// the answer to the one it brought.
func (s *Service) watchInvite(inv ShareInvite) {
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-s.stop:
			return
		case <-tick.C:
		}
		if !s.readShare() {
			return
		}
		s.mu.Lock()
		current, waiting := s.snap.Share.Invite.ID == inv.ID, len(s.snap.Share.Requests) > 0
		s.mu.Unlock()
		if current && time.Now().UnixMilli() >= inv.ExpiresAt {
			s.updateShare(func(sh *Share) {
				if sh.Invite.ID == inv.ID {
					sh.Invite = ShareInvite{}
				}
			})
			current = false
		}
		if !current && !waiting {
			return
		}
	}
}

// CancelInvite makes the invitation useless.
func (s *Service) CancelInvite() {
	s.shareOp(func() string { s.dropInvite(); return "" })
}

func (s *Service) dropInvite() {
	s.mu.Lock()
	id := s.snap.Share.Invite.ID
	s.mu.Unlock()
	if id == "" {
		return
	}
	_ = RemoteCancelInvite(id) // it may have been used or have run out
	s.updateShare(func(sh *Share) { sh.Invite = ShareInvite{} })
}

// AnswerRequest approves or refuses the device that asked as id.
func (s *Service) AnswerRequest(id string, approve bool) {
	s.shareOp(func() string {
		if err := RemoteAnswer(id, approve); err != nil {
			if err.Error() == "expired" {
				return "這個要求已過期"
			}
			return RemoteErrText(err.Error())
		}
		if approve { // an invitation works once
			s.updateShare(func(sh *Share) { sh.Invite = ShareInvite{} })
		}
		return ""
	})
}

// RevokeGrant ends a device's access.
func (s *Service) RevokeGrant(id string) {
	s.shareOp(func() string {
		if err := RemoteRevoke(id); err != nil {
			return RemoteErrText(err.Error())
		}
		return ""
	})
}

// readShare reads how sharing stands; false when the store is closed.
func (s *Service) readShare() bool {
	st, err := RemoteStatus()
	if err != nil || !st.Running {
		s.updateShare(func(sh *Share) { *sh = Share{Busy: sh.Busy, Err: sh.Err} })
		return false
	}
	var reqs []ShareRequest
	var grants []ShareGrant
	var addrs []ShareAddress
	if st.On {
		reqs, _ = RemoteRequests()
		grants, _ = RemoteGrants()
		member := s.memberGrants()
		grants = slices.DeleteFunc(grants, func(g ShareGrant) bool { return g.State != "active" || member[g.ID] })
		addrs = shareAddresses()
	}
	s.updateShare(func(sh *Share) {
		sh.ShareStatus, sh.Requests, sh.Grants, sh.Addresses = st, reqs, grants, addrs
	})
	return true
}
