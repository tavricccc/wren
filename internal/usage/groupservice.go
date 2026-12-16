package usage

import (
	"log"
	"path/filepath"
	"slices"
	"time"
)

// The service's part in the device group: this PC is in it while it both
// shares its usage and reads others'.

// groupEvery is how often the members are asked for news while nobody looks.
const groupEvery = time.Minute

func (s *Service) newGroup(dir string) *group {
	file := ""
	if dir != "" {
		file = filepath.Join(dir, "group.json.gz")
	}
	scan := func() ([]WindowMessage, error) {
		now := time.Now()
		wu, err := WindowUsageFetch("", now.AddDate(0, 0, -DashDays).UnixMilli(), now.UnixMilli())
		if err != nil {
			return nil, err
		}
		return wu.Messages, nil
	}
	return newGroup(engineSelf, scan, file, s.groupChanged)
}

func (s *Service) inGroup() (in, watched bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cfg.Devices && s.cfg.Share, s.visible
}

func (s *Service) groupLoop() {
	tick := time.NewTicker(groupLiveAge)
	defer tick.Stop()
	var last time.Time
	lastErr := ""
	woken := true
	for {
		in, watched := s.inGroup()
		switch {
		case !in:
			s.group.close()
			s.groupChanged()
		case woken || watched || time.Since(last) >= groupEvery:
			last = time.Now()
			msg := ""
			if err := s.group.sync(watched); err != nil {
				msg = err.Error()
			}
			if msg != "" && msg != lastErr {
				log.Printf("usage: group: %s", msg)
			}
			lastErr = msg
			if in, _ := s.inGroup(); in && len(s.group.removed()) > 0 {
				s.storeMu.Lock()
				s.unlinkRemoved()
				s.storeMu.Unlock()
				s.signalStore()
			}
		}
		select {
		case <-s.stop:
			return
		case <-tick.C:
			woken = false
		case <-s.groupWake:
			woken = true
		}
	}
}

// groupChanged publishes the members' usage.
func (s *Service) groupChanged() {
	var devs []Device
	if in, _ := s.inGroup(); in {
		devs = s.group.devices(time.Now())
	}
	s.mu.Lock()
	if len(devs) == 0 && len(s.groupDevs) == 0 {
		s.mu.Unlock()
		return
	}
	s.groupDevs = devs
	s.joinDevices()
	cp := s.snap
	s.mu.Unlock()
	s.publish(&cp)
}

// joinDevices lists the group's members, then the devices that only the
// engine reads; under mu.
func (s *Service) joinDevices() {
	devs := slices.Clone(s.groupDevs)
	for _, d := range s.engineDevs {
		if !slices.ContainsFunc(s.groupDevs, func(m Device) bool { return m.Key == d.Key }) {
			devs = append(devs, d)
		}
	}
	s.snap.Devices = devs
}

// memberGrants are the engine's ids of the access given to group members.
func (s *Service) memberGrants() map[string]bool {
	out := map[string]bool{}
	if in, _ := s.inGroup(); !in {
		return out
	}
	g := s.group
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, l := range g.self.Links {
		if l.Grant != "" && g.members[l.Key] != nil {
			out[l.Grant] = true
		}
	}
	return out
}

// keepScopeApproved allows the engine to share again after the scanned
// folders changed. That ends the access of devices that read through the
// engine, so it is only done by itself when there are none but members.
func (s *Service) keepScopeApproved() {
	in, _ := s.inGroup()
	s.mu.Lock()
	sh := s.snap.Share
	s.mu.Unlock()
	if !in || !sh.On || sh.Approved || len(sh.Grants) > 0 {
		return
	}
	s.storeMu.Lock()
	err := RemoteApproveScope()
	s.storeMu.Unlock()
	if err != nil {
		log.Printf("usage: approve scope: %v", err)
		return
	}
	s.readShare()
}

// unlinkRemoved has the engine end the links that a removal from the group
// has; under storeMu, with the store open.
func (s *Service) unlinkRemoved() {
	for _, l := range s.group.removed() {
		var err error
		if l.Grant != "" {
			err = RemoteRevoke(l.Grant)
		} else {
			err = RemotePeerRemove(l.Key)
		}
		if err != nil {
			log.Printf("usage: unlink a removed device: %v", err)
		}
	}
}

// LeaveGroup takes this PC out of the group and stops sharing its usage.
func (s *Service) LeaveGroup() {
	s.shareOp(func() string {
		s.group.leave()
		s.unlinkRemoved()
		if err := RemoteSetSharing(false); err != nil {
			return "無法停止分享，請再試一次"
		}
		s.updateShare(func(sh *Share) { sh.Invite = ShareInvite{} })
		return ""
	})
}

// recent are messages from since on.
func recent(msgs []WindowMessage, since int64) []WindowMessage {
	var out []WindowMessage
	for _, m := range msgs {
		if m.Timestamp >= since {
			out = append(out, m)
		}
	}
	return out
}

// DevicesLive are the last ten minutes' messages of the group's members.
func DevicesLive(devs []Device, now time.Time) []WindowMessage {
	var out []WindowMessage
	for _, d := range devs {
		if d.Group {
			out = append(out, recent(d.Messages, now.Add(-10*time.Minute).UnixMilli())...)
		}
	}
	return out
}

// DevicesToday is what other devices used since midnight.
func DevicesToday(devs []Device, now time.Time) DashCell {
	var c DashCell
	for _, d := range devs {
		for _, m := range recent(d.Messages, time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).UnixMilli()) {
			c.add(m)
		}
	}
	return c
}

// DevicesPerMin is how many tokens the group's members used in the last minute.
func DevicesPerMin(devs []Device, now time.Time) float64 {
	n := 0.0
	for _, m := range recent(DevicesLive(devs, now), now.Add(-time.Minute).UnixMilli()) {
		n += float64(m.Tokens())
	}
	return n
}
