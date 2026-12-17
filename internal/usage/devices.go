package usage

import (
	"log"
	"slices"
	"strings"
	"sync"
	"time"
)

// A device answers two reads at once and then one a minute, and a round
// takes two: by day and by hour.
const (
	deviceEvery    = 5 * time.Minute
	deviceMinEvery = 2 * time.Minute // when asked to refresh
	maxDevices     = 16              // read, as in Syrtis
)

// PairPhase is how far linking another device has come.
type PairPhase int

const (
	PairIdle    PairPhase = iota
	PairOpening           // reading the invitation
	PairConfirm           // Target is shown, to be confirmed
	PairAsking            // connecting
	PairWaiting           // Code is shown, the other device has to approve
	PairDone
	PairFailed // Err says why
)

// PairState is the linking of another device under way.
type PairState struct {
	Phase  PairPhase
	Target string
	Code   string
	Err    string // for RemoteErrText
}

// Busy reports whether linking is neither over nor waiting for the user.
func (p PairState) Busy() bool {
	return p.Phase == PairOpening || p.Phase == PairAsking || p.Phase == PairWaiting
}

func (s *Service) signalStore() {
	select {
	case s.deviceWake <- struct{}{}:
	default:
	}
}

func (s *Service) signalDevices() {
	s.signalStore()
	select {
	case s.groupWake <- struct{}{}:
	default:
	}
}

// deviceLoop opens the device store while this PC shares its usage or reads
// others', and reads theirs while the dashboard shows it.
func (s *Service) deviceLoop() {
	tick := time.NewTicker(time.Minute) // also retries a store that is busy
	defer tick.Stop()
	for {
		s.syncDevices()
		select {
		case <-s.stop:
			return
		case <-tick.C:
		case <-s.deviceWake:
		}
	}
}

func (s *Service) syncDevices() {
	s.mu.Lock()
	receive, share, dash, force := s.cfg.Devices, s.cfg.Share, s.dash, s.wantDevices
	s.wantDevices = false
	prev := s.engineDevs
	s.mu.Unlock()

	s.storeMu.Lock()
	if !receive && !share {
		wasOpen := s.devicesOpen
		if wasOpen {
			if err := RemoteStop(); err != nil {
				log.Printf("usage: close devices: %v", err)
			}
			s.devicesOpen = false
		}
		s.storeMu.Unlock()
		if wasOpen {
			clear(s.deviceTried)
			s.setDevices(nil, "")
			s.readShare()
		}
		return
	}
	s.devicesOpen = true // so turning it off closes what a failed start left
	err := RemoteStart()
	s.storeMu.Unlock()
	if err != nil {
		s.setDevices(prev, err.Error())
		return
	}
	s.readShare()
	s.keepScopeApproved()
	if !receive {
		clear(s.deviceTried)
		s.setDevices(nil, "")
		return
	}
	peers, err := RemotePeers()
	if err != nil {
		s.setDevices(prev, err.Error())
		return
	}
	devs := mergeDevices(prev, peers)
	s.setDevices(devs, "")
	if !dash {
		return
	}

	every := deviceEvery
	if force {
		every = deviceMinEvery
	}
	var due []int
	for i, d := range devs {
		if d.Access == "active" && i < maxDevices && !s.group.has(d.Key) && time.Since(s.deviceTried[d.Key]) >= every {
			due = append(due, i)
		}
	}
	if len(due) == 0 {
		return
	}
	tz, err := localTimezone()
	if err != nil {
		log.Printf("usage: %v", err)
		s.setDevices(devs, "timezone")
		return
	}
	devs = slices.Clone(devs)
	var wg sync.WaitGroup
	for _, i := range due {
		s.deviceTried[devs[i].Key] = time.Now()
		wg.Go(func() { devs[i] = readDevice(devs[i], tz, time.Now()) })
	}
	wg.Wait()
	for _, i := range due {
		if devs[i].State != "fresh" { // try again sooner
			s.deviceTried[devs[i].Key] = time.Now().Add(deviceMinEvery - deviceEvery)
		}
	}
	s.setDevices(devs, "")
}

// mergeDevices lists the peers, with what is already known of them.
func mergeDevices(prev []Device, peers []RemotePeer) []Device {
	var out []Device
	for _, p := range peers {
		d := newDevice(p)
		if i := slices.IndexFunc(prev, func(o Device) bool { return o.Key == p.Key }); i >= 0 {
			o := prev[i]
			o.Name, o.Address, o.Access = d.Name, d.Address, d.Access
			d = o
		}
		if d.Access != "active" {
			d.Messages = nil
		}
		out = append(out, d)
	}
	return out
}

func (s *Service) setDevices(devs []Device, errClass string) {
	s.mu.Lock()
	s.engineDevs, s.snap.DevicesErr = devs, errClass
	s.joinDevices()
	cp := s.snap
	s.mu.Unlock()
	s.publish(&cp)
}

// readDevice asks d for its usage. A failed read keeps the usage it has.
func readDevice(d Device, tz string, now time.Time) Device {
	graph, err := remoteGraph(d.Key, tz)
	var hourly *remoteHourlyPayload
	if err == nil {
		hourly, err = remoteHourly(d.Key, tz)
	}
	if err != nil {
		d.State, d.Reason = "unavailable", "error"
		return d
	}
	return d.read(graph, hourly, now)
}

func (d Device) read(graph *remoteGraphPayload, hourly *remoteHourlyPayload, now time.Time) Device {
	g, h := answer(graph.Devices), answer(hourly.Devices)
	worst := g
	if g.State == "fresh" {
		worst = h
	}
	d.State, d.Reason = worst.State, worst.Reason
	if !g.merged() || !h.merged() {
		return d
	}
	d.Messages = remoteMessages(&graph.UsagePayload, &hourly.HourlyReport, now.AddDate(0, 0, -DashDays), now)
	d.CostIncomplete = g.CostIncomplete
	if at := min(g.LastSuccessAt, h.LastSuccessAt); at > 0 {
		d.At = time.Unix(at, 0)
	} else if d.State == "fresh" {
		d.At = now
	}
	return d
}

// RemoveDevice forgets a paired device, or takes it out of the group.
func (s *Service) RemoveDevice(key string) {
	go func() {
		if s.group.has(key) {
			s.group.remove(key)
			s.groupChanged()
			s.signalDevices()
			return
		}
		if err := RemotePeerRemove(key); err != nil {
			log.Printf("usage: remove device: %v", err)
		}
		s.signalDevices()
	}()
}

// setPair moves linking on, unless attempt gen was given up.
func (s *Service) setPair(gen int, p PairState) bool {
	s.mu.Lock()
	if gen != s.pairGen {
		s.mu.Unlock()
		return false
	}
	s.snap.Pair = p
	cp := s.snap
	s.mu.Unlock()
	s.publish(&cp)
	return true
}

// PairOpen starts linking the device an invitation came from: it reads the
// address the invitation leads to, for the user to confirm.
func (s *Service) PairOpen(invite string) {
	invite = strings.TrimSpace(invite)
	s.mu.Lock()
	s.pairGen++
	gen := s.pairGen
	s.pairInvite = invite
	s.mu.Unlock()
	s.setPair(gen, PairState{Phase: PairOpening})
	go func() {
		t, err := PairDestination(invite)
		if err != nil {
			s.setPair(gen, PairState{Phase: PairFailed, Err: err.Error()})
			return
		}
		s.setPair(gen, PairState{Phase: PairConfirm, Target: t.String()})
	}()
}

// PairConfirm connects to the confirmed address and waits for the other
// device to approve.
func (s *Service) PairConfirm() {
	s.mu.Lock()
	if s.snap.Pair.Phase != PairConfirm {
		s.mu.Unlock()
		return
	}
	gen, invite, target := s.pairGen, s.pairInvite, s.snap.Pair.Target
	s.pairInvite = ""
	s.mu.Unlock()
	s.setPair(gen, PairState{Phase: PairAsking, Target: target})
	go func() {
		claim, err := PairClaimInvite(invite)
		if err != nil {
			s.setPair(gen, PairState{Phase: PairFailed, Err: err.Error()})
			return
		}
		s.setPair(gen, PairState{Phase: PairWaiting, Target: target, Code: claim.Code})
		// The wait cannot be cut short, so it also runs out after a cancel.
		key, err := PairPoll(claim.Handle)
		if err != nil {
			s.setPair(gen, PairState{Phase: PairFailed, Err: err.Error()})
			return
		}
		if !s.setPair(gen, PairState{Phase: PairDone}) && !s.hasDevice(key) {
			// approved after the user gave up: do not keep it
			s.RemoveDevice(key)
			return
		}
		s.signalDevices()
	}()
}

// PairCancel gives up the linking under way, or clears its result.
func (s *Service) PairCancel() {
	s.mu.Lock()
	s.pairGen++
	gen := s.pairGen
	s.pairInvite = ""
	s.mu.Unlock()
	s.setPair(gen, PairState{})
}

// hasDevice reports whether the device was linked before.
func (s *Service) hasDevice(key string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.ContainsFunc(s.snap.Devices, func(d Device) bool { return d.Key == key })
}
