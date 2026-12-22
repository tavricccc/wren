package usage

import (
	"log"
	"sync"
	"time"
)

// logEvery is how often the usage page reads the log again. The engine
// answers from what it has for 30 seconds, so asking sooner is no use.
const logEvery = 35 * time.Second

// Snapshot is an immutable point-in-time view published to the UI.
type Snapshot struct {
	Available  bool
	Refreshing bool
	Messages   []WindowMessage // the last DashDays days, once the usage page was opened
	Live       []WindowMessage // the last ten minutes of them
	MessagesAt time.Time       // when Messages came; zero while they have not
	Devices    []Device        // other devices paired with this PC
	DevicesErr string          // why they cannot be read, for RemoteErrText
	Pair       PairState
	Share      Share // sharing this PC's usage
}

// Service runs all blocking tb_core_ffi calls on background goroutines and
// publishes immutable snapshots to the UI callback.
type Service struct {
	mu         sync.Mutex
	snap       Snapshot
	cfg        DataConfig
	open       bool // the popup is
	dash       bool // and shows the usage page
	onChange   func(*Snapshot)
	stop       chan struct{}
	wake       chan struct{}
	wantLog    bool // read the log
	wantFresh  bool // and not from what the engine has kept
	wantConfig bool
	started    bool

	deviceWake  chan struct{}
	wantDevices bool                 // read the devices again soon
	storeMu     sync.Mutex           // held to open, close or change the engine's device store
	devicesOpen bool                 // it is open; under storeMu
	deviceTried map[string]time.Time // when each was last read; deviceLoop only
	pairInvite  string               // secret, kept until it is claimed
	pairGen     int                  // counts pairing attempts

	group      *group
	groupWake  chan struct{}
	engineDevs []Device // the devices read through the engine
	groupDevs  []Device // and the group's
}

// NewService creates a usage polling service. Call ApplyEnv before Start.
func NewService(cfg DataConfig, onChange func(*Snapshot)) *Service {
	ApplyEnv(cfg)
	s := &Service{
		cfg:      cfg,
		onChange: onChange,
		stop:     make(chan struct{}),
		wake:     make(chan struct{}, 1),

		deviceWake:  make(chan struct{}, 1),
		deviceTried: map[string]time.Time{},
		snap: Snapshot{
			Available: Available(),
		},
		groupWake: make(chan struct{}, 1),
	}
	s.group = s.newGroup(cfg.Dir)
	return s
}

// Snapshot returns a copy of the latest published snapshot.
func (s *Service) Snapshot() *Snapshot {
	s.mu.Lock()
	cp := s.snap
	s.mu.Unlock()
	return &cp
}

// Start launches the background polling goroutines.
func (s *Service) Start() {
	s.mu.Lock()
	if s.started {
		s.mu.Unlock()
		return
	}
	s.started = true
	s.wantConfig = true
	s.mu.Unlock()

	go s.loop()
}

// Stop halts background polling.
func (s *Service) Stop() {
	select {
	case <-s.stop:
	default:
		close(s.stop)
		s.group.close()
		s.group.save(true)
	}
}

// SetShown informs the service whether the popup is open, and whether it
// shows the usage page: only then is the log read. The log is kept until the
// popup closes.
func (s *Service) SetShown(open, dash bool) {
	dash = dash && open
	s.mu.Lock()
	opened := dash && !s.dash
	s.open, s.dash = open, dash
	if !dash {
		s.snap.Refreshing = false
	}
	if !open {
		s.snap.Messages, s.snap.Live, s.snap.MessagesAt = nil, nil, time.Time{}
	}
	if opened && time.Since(s.snap.MessagesAt) > logEvery {
		s.wantLog = true
	}
	s.mu.Unlock()
	if opened {
		s.signal()
		s.signalDevices()
	}
}

// RefreshNow reads the log and the devices again at once.
func (s *Service) RefreshNow() {
	s.mu.Lock()
	s.refresh()
	cp := s.snap
	s.mu.Unlock()
	s.publish(&cp)
	s.signal()
	s.signalDevices()
}

// refresh asks for everything anew; under mu.
func (s *Service) refresh() {
	s.wantLog, s.wantFresh, s.wantDevices = true, true, true
	s.snap.Refreshing = s.dash
}

// UpdateConfig re-applies agent env vars and native roots, then refreshes.
func (s *Service) UpdateConfig(cfg DataConfig) {
	ApplyEnv(cfg)
	s.mu.Lock()
	s.cfg = cfg
	s.wantConfig = true
	s.refresh()
	if !s.dash { // read when the page opens
		s.snap.Messages, s.snap.Live, s.snap.MessagesAt = nil, nil, time.Time{}
	}
	cp := s.snap
	s.mu.Unlock()
	s.publish(&cp)
	s.signal()
}

func (s *Service) signal() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *Service) publish(cp *Snapshot) {
	if s.onChange != nil {
		s.onChange(cp)
	}
}

func (s *Service) loop() {
	if !Available() {
		return
	}
	tick := time.NewTicker(logEvery)
	defer tick.Stop()

	s.applyPendingConfig()
	go s.deviceLoop() // after the roots, which the device store opens with
	go s.groupLoop()

	for {
		select {
		case <-s.stop:
			return
		case <-tick.C:
			s.mu.Lock()
			s.wantLog = s.wantLog || s.dash
			s.mu.Unlock()
		case <-s.wake:
			if s.applyPendingConfig() {
				s.signalDevices()
			}
		}
		s.fetchLog()
	}
}

// applyPendingConfig pushes a changed configuration to the engine; it
// reports whether there was one.
func (s *Service) applyPendingConfig() bool {
	s.mu.Lock()
	if !s.wantConfig {
		s.mu.Unlock()
		return false
	}
	cfg := s.cfg
	s.wantConfig = false
	s.mu.Unlock()

	ApplyEnv(cfg)
	if err := PushRoots(cfg); err != nil {
		log.Printf("usage: push roots: %v", err)
	}
	return true
}

// fetchLog reads the log if it is wanted and the usage page shows it.
func (s *Service) fetchLog() {
	s.mu.Lock()
	if !s.wantLog || !s.dash {
		s.mu.Unlock()
		return
	}
	fresh := s.wantFresh
	s.wantLog, s.wantFresh = false, false
	s.mu.Unlock()

	now := time.Now()
	msgs, err := readLog(now, fresh)
	if err != nil {
		log.Printf("usage: messages: %v", err)
	}

	s.mu.Lock()
	s.snap.Refreshing = false
	if err == nil && s.open { // an error keeps what there was
		s.snap.Messages = msgs
		s.snap.Live = recent(msgs, now.Add(-10*time.Minute).UnixMilli())
		s.snap.MessagesAt = now
	}
	cp := s.snap
	s.mu.Unlock()
	s.publish(&cp)
}
