package usage

import (
	"log"
	"slices"
	"strings"
	"sync"
	"time"
)

// Snapshot is an immutable point-in-time view published to the UI.
type Snapshot struct {
	Available       bool
	Loading         bool
	Refreshing      bool
	QuotaLoading    bool
	Err             string
	TokensPerMin    float64
	Trace           []TraceBucket
	Graph           *UsagePayload
	Models          *ModelReport
	Agents          *AgentsReport
	Hourly          *HourlyReport
	Quota           *AgentUsagePayload
	QuotaHistory    []QuotaHistorySeries
	PiSubscriptions []string // plans pi is signed in to
	WindowUsage     *WindowUsage
	Messages        []WindowMessage // the last DashDays days, while the dashboard is open
	Live            []WindowMessage // the last ten minutes, while the dashboard is open
	MessagesAt      time.Time       // when Messages came; zero while they have not
	Colors          *ModelColorMap
	ClientTabs      []string
	Year            string
	ClientFilter    []string // active filter passed to hourly/agents reports
	ReportsAt       time.Time
	QuotaAt         time.Time
	RateAt          time.Time
	Devices         []Device // other devices paired with this PC
	DevicesErr      string   // why they cannot be read, for RemoteErrText
	Pair            PairState
	Share           Share // sharing this PC's usage
}

// Service runs all blocking tb_core_ffi calls on background goroutines and
// publishes immutable snapshots to the UI callback.
type Service struct {
	mu          sync.Mutex
	snap        Snapshot
	cfg         DataConfig
	visible     bool
	shown       map[string]bool // which windows show usage
	dash        bool            // the dashboard is among them
	year        string
	clients     []string
	maxPubGen   uint64
	onChange    func(*Snapshot)
	stop        chan struct{}
	wake        chan struct{}
	wantRefresh bool
	wantQuota   bool
	wantReports bool
	wantConfig  bool
	started     bool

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
			Available:    Available(),
			Loading:      true,
			QuotaLoading: true,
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
	s.wantQuota = true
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

// SetVisible informs the service whether the popup is open.
func (s *Service) SetVisible(vis bool) { s.SetShown("popup", vis) }

// SetShown informs the service whether the window named who shows usage:
// it polls while any does. The "dashboard" also wants the message log.
func (s *Service) SetShown(who string, vis bool) {
	s.mu.Lock()
	if s.shown == nil {
		s.shown = map[string]bool{}
	}
	wasDash := s.dash
	s.shown[who] = vis
	any := false
	for _, v := range s.shown {
		any = any || v
	}
	s.dash = s.shown["dashboard"]
	changed := s.visible != any || s.dash != wasDash
	s.visible = any
	if s.dash && !wasDash {
		s.wantReports = true
	}
	if !s.dash {
		s.snap.Messages, s.snap.Live, s.snap.MessagesAt = nil, nil, time.Time{}
	}
	if any {
		if time.Since(s.snap.ReportsAt) > 25*time.Second || s.snap.Graph == nil {
			s.wantReports = true
		}
		if time.Since(s.snap.QuotaAt) > 30*time.Second || s.snap.Quota == nil {
			s.wantQuota = true
		}
	}
	s.mu.Unlock()
	if any || changed {
		s.signal()
	}
}

// SetScope updates the year and client filter for hourly/agents reports.
func (s *Service) SetScope(year string, clients []string) {
	s.mu.Lock()
	if s.year == year && slices.Equal(s.clients, clients) {
		s.mu.Unlock()
		return
	}
	s.year = year
	s.clients = slices.Clone(clients)
	s.wantReports = true
	s.mu.Unlock()
	s.signal()
}

// RefreshNow forces an immediate refresh of reports, rate, and quota.
func (s *Service) RefreshNow() {
	s.mu.Lock()
	s.wantRefresh = true
	s.wantReports = true
	s.wantQuota = true
	s.snap.Refreshing = true
	cp := s.snap
	s.mu.Unlock()
	s.publish(&cp)
	s.signal()
}

// UpdateConfig re-applies agent env vars and native roots, then refreshes.
func (s *Service) UpdateConfig(cfg DataConfig) {
	ApplyEnv(cfg)
	s.mu.Lock()
	s.cfg = cfg
	s.wantConfig = true
	s.wantRefresh = true
	s.wantReports = true
	s.wantQuota = true
	s.snap.Refreshing = true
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
		s.mu.Lock()
		s.snap.Available = false
		s.snap.Loading = false
		s.snap.QuotaLoading = false
		s.snap.Err = ErrUnavailable.Error()
		cp := s.snap
		s.mu.Unlock()
		s.publish(&cp)
		return
	}

	rateTick := time.NewTicker(10 * time.Second)
	reportTick := time.NewTicker(30 * time.Second)
	quotaTick := time.NewTicker(5 * time.Minute)
	defer rateTick.Stop()
	defer reportTick.Stop()
	defer quotaTick.Stop()

	// Dedicated quota worker so slow network requests never stall local reports or rate.
	quotaWake := make(chan struct{}, 1)
	go s.quotaLoop(quotaWake)

	// Push initial roots, then kick off quota fetch in parallel with local reports
	// so OAuth quota cards arrive as quickly as possible.
	s.applyPendingConfig()
	go s.deviceLoop() // after the roots, which the device store opens with
	go s.groupLoop()
	select {
	case quotaWake <- struct{}{}:
	default:
	}
	s.fetchRate()
	s.fetchReports(false)

	for {
		select {
		case <-s.stop:
			return
		case <-rateTick.C:
			if s.isVisible() {
				s.fetchRate()
			}
		case <-reportTick.C:
			if s.isVisible() {
				s.fetchReports(false)
			}
		case <-quotaTick.C:
			select {
			case quotaWake <- struct{}{}:
			default:
			}
		case <-s.wake:
			s.applyPendingConfig()
			s.mu.Lock()
			doRef := s.wantRefresh
			doRep := s.wantReports
			doQ := s.wantQuota
			vis := s.visible
			s.wantRefresh, s.wantReports, s.wantQuota = false, false, false
			s.wantDevices = s.wantDevices || doRef
			s.mu.Unlock()
			s.signalDevices()

			if vis || doRef {
				s.fetchRate()
			}
			if doQ {
				select {
				case quotaWake <- struct{}{}:
				default:
				}
			}
			if doRep || doRef {
				s.fetchReports(doRef)
			}
		}
	}
}

func (s *Service) wantsDash() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.dash
}

func (s *Service) isVisible() bool {
	s.mu.Lock()
	v := s.visible
	s.mu.Unlock()
	return v
}

func (s *Service) applyPendingConfig() {
	s.mu.Lock()
	if !s.wantConfig {
		s.mu.Unlock()
		return
	}
	cfg := s.cfg
	s.wantConfig = false
	s.mu.Unlock()

	ApplyEnv(cfg)
	if err := PushRoots(cfg); err != nil {
		log.Printf("usage: push roots: %v", err)
	}
}

func (s *Service) fetchRate() {
	rate, err := TokensPerMin()
	trace, _ := UsageTrace(600)
	if err != nil {
		return
	}
	var live []WindowMessage
	dash := s.wantsDash()
	if dash {
		now := time.Now()
		if wu, err := WindowUsageFetch("", now.Add(-10*time.Minute).UnixMilli(), now.UnixMilli()); err == nil {
			live = wu.Messages
		}
	}
	s.mu.Lock()
	s.snap.TokensPerMin = rate
	s.snap.Trace = trace
	if dash && s.dash {
		s.snap.Live = live
	}
	s.snap.RateAt = time.Now()
	cp := s.snap
	s.mu.Unlock()
	s.publish(&cp)
}

func (s *Service) fetchReports(force bool) {
	s.mu.Lock()
	year := s.year
	clients := slices.Clone(s.clients)
	s.mu.Unlock()

	graph, gErr := Graph(year, force)
	models, mErr := ModelReportFetch(year)
	hourly, hErr := HourlyReportFetch(year, clients)
	agents, aErr := AgentsReportFetch(year, clients)
	var msgs *WindowUsage
	var wErr error
	dash := s.wantsDash()
	if dash {
		now := time.Now()
		msgs, wErr = WindowUsageFetch("", now.AddDate(0, 0, -DashDays).UnixMilli(), now.UnixMilli())
		if wErr != nil {
			log.Printf("usage: messages: %v", wErr)
		}
	}

	// Keep last-good values on error (never blank the UI).
	s.mu.Lock()
	s.snap.Available = true
	s.snap.Loading = false
	s.snap.Refreshing = false
	s.snap.Year = year
	s.snap.ClientFilter = clients
	if gErr == nil && graph != nil {
		s.snap.Graph = graph
		s.snap.ReportsAt = time.Now()
		s.snap.Err = ""
	} else if gErr != nil && s.snap.Graph == nil {
		s.snap.Err = gErr.Error()
	}
	if mErr == nil && models != nil {
		s.snap.Models = models
	}
	if hErr == nil && hourly != nil {
		s.snap.Hourly = hourly
	}
	if aErr == nil && agents != nil {
		s.snap.Agents = agents
	}
	if dash && s.dash && wErr == nil && msgs != nil {
		s.snap.Messages = msgs.Messages
		s.snap.MessagesAt = time.Now()
	}
	if s.snap.Graph != nil || s.snap.Models != nil {
		s.snap.Colors = NewModelColorMap(s.snap.Models, s.snap.Graph)
		s.snap.ClientTabs = BuildClientTabs(s.snap.Graph, s.snap.Quota)
	}
	cp := s.snap
	s.mu.Unlock()
	s.publish(&cp)
}

func (s *Service) quotaLoop(wake <-chan struct{}) {
	for {
		select {
		case <-s.stop:
			return
		case <-wake:
			s.fetchQuota()
		}
	}
}

func (s *Service) fetchQuota() {
	q, qErr := AgentUsageFetch()
	hist, hErr := QuotaHistoryFetch()
	piSubs := PiSubscriptions()

	// Fetch window messages covering up to the last 14 days (or oldest considered cycle,
	// capped to 30 days to keep scans fast) for Quota lens API-equivalent estimates.
	var winUsage *WindowUsage
	if hErr == nil && len(hist) > 0 {
		nowMs := time.Now().UnixMilli()
		fromMs := nowMs - 14*24*3600*1000
		minLimit := nowMs - 30*24*3600*1000
		for _, ser := range hist {
			cycles := foldCycles(ser.Samples)
			if len(cycles) > 16 {
				cycles = cycles[:16]
			}
			for _, cy := range cycles {
				if cy.FirstSampleMs > 0 && cy.FirstSampleMs < fromMs {
					fromMs = cy.FirstSampleMs
				}
			}
		}
		if fromMs < minLimit {
			fromMs = minLimit
		}
		if wu, err := WindowUsageFetch("", fromMs, nowMs); err == nil {
			winUsage = wu
		}
	}

	s.mu.Lock()
	s.snap.QuotaLoading = false
	s.snap.PiSubscriptions = piSubs
	if qErr == nil && q != nil {
		accept := true
		if q.PublicationGeneration != nil {
			if *q.PublicationGeneration < s.maxPubGen {
				accept = false
			} else {
				s.maxPubGen = *q.PublicationGeneration
			}
		}
		if accept {
			s.snap.Quota = mergeQuotaLastGood(s.snap.Quota, q)
			s.snap.QuotaAt = time.Now()
			s.snap.ClientTabs = BuildClientTabs(s.snap.Graph, s.snap.Quota)
		}
	} else if qErr != nil && !strings.Contains(qErr.Error(), "unconfigured") {
		log.Printf("usage: quota fetch: %v", qErr)
	}
	if hErr == nil {
		s.snap.QuotaHistory = hist
	}
	if winUsage != nil {
		s.snap.WindowUsage = winUsage
	}
	cp := s.snap
	s.mu.Unlock()
	s.publish(&cp)
}

// mergeQuotaLastGood preserves last-good windows per (clientId, accountKey) when a
// transient provider error (e.g. HTTP 429) returns an empty window list.
func mergeQuotaLastGood(prev, next *AgentUsagePayload) *AgentUsagePayload {
	if prev == nil || next == nil {
		return next
	}
	type key struct{ client, acct string }
	prevByKey := make(map[key]AgentUsageSnapshot, len(prev.Agents))
	for _, a := range prev.Agents {
		if len(a.Windows) > 0 {
			prevByKey[key{a.ClientID, a.AccountKey}] = a
		}
	}
	if len(prevByKey) == 0 {
		return next
	}
	cp := *next
	cp.Agents = slices.Clone(next.Agents)
	for i := range cp.Agents {
		a := &cp.Agents[i]
		if len(a.Windows) == 0 && a.Error != "" && !a.IsSetupPlaceholder() {
			if old, ok := prevByKey[key{a.ClientID, a.AccountKey}]; ok {
				a.Windows = old.Windows
				if a.Identity == nil {
					a.Identity = old.Identity
				}
				if a.HistoryScope == nil {
					a.HistoryScope = old.HistoryScope
				}
			}
		}
	}
	return &cp
}
