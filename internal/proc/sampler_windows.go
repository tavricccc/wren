package proc

import (
	"errors"
	"os"
	"runtime"
	"sort"
	"strings"
	"time"

	"golang.org/x/sys/windows"
)

// static is what does not change during a process's life.
type static struct {
	path, cmd, cwd, user string
	limited              bool
}

type prev struct {
	cpu        time.Duration
	read, writ uint64
}

// Sampler takes successive snapshots and computes rates between them.
type Sampler struct {
	statics map[Key]static
	prevs   map[Key]prev
	last    time.Time
	ncpu    float64
	self    string
}

func NewSampler() *Sampler {
	s := &Sampler{statics: map[Key]static{}, prevs: map[Key]prev{}, ncpu: float64(runtime.NumCPU())}
	if h, err := open(uint32(os.Getpid()), windows.PROCESS_QUERY_LIMITED_INFORMATION); err == nil {
		s.self = userName(h)
		windows.CloseHandle(h)
	}
	return s
}

// User is the account wingo runs as (DOMAIN-less name).
func (s *Sampler) User() string { return s.self }

// Snapshot is all processes at one moment.
type Snapshot struct {
	At     time.Time
	List   []*Process
	ByPID  map[uint32]*Process
	Groups []*Group
}

// Sample enumerates processes. Rates are zero on the first call.
func (s *Sampler) Sample() (*Snapshot, error) {
	ents, err := snapshotEntries()
	if err != nil {
		return nil, err
	}
	now := time.Now()
	dt := now.Sub(s.last).Seconds()
	first := s.last.IsZero()
	s.last = now
	ports := listeningPorts()

	snap := &Snapshot{At: now, ByPID: make(map[uint32]*Process, len(ents))}
	seen := make(map[Key]bool, len(ents))
	nextPrev := make(map[Key]prev, len(ents))
	for _, e := range ents {
		if e.pid == 0 {
			continue
		}
		p := &Process{PPID: e.ppid, Name: e.exe, NetRate: -1, GPU: -1}
		p.PID = e.pid
		h, err := open(e.pid, windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.PROCESS_VM_READ)
		if err != nil {
			h, err = open(e.pid, windows.PROCESS_QUERY_LIMITED_INFORMATION)
		}
		if err != nil {
			p.Limited = true
		} else {
			created, cpu, ok := times(h)
			if ok {
				p.Created = created.UnixNano()
				p.Started = created
			}
			st, have := s.statics[p.Key]
			if !have {
				st = static{path: imagePath(h), cmd: commandLine(h), cwd: workingDir(h), user: userName(h)}
				st.limited = st.cmd == ""
				s.statics[p.Key] = st
			}
			p.Path, p.Cmd, p.Cwd, p.User, p.Limited = st.path, st.cmd, st.cwd, st.user, st.limited
			p.Mem = memory(h)
			r, w := io(h)
			if pv, ok := s.prevs[p.Key]; ok && !first && dt > 0 {
				p.CPU = max(0, (cpu-pv.cpu).Seconds()/dt/s.ncpu*100)
				if r >= pv.read {
					p.ReadRate = float64(r-pv.read) / dt
				}
				if w >= pv.writ {
					p.WriteRate = float64(w-pv.writ) / dt
				}
			}
			nextPrev[p.Key] = prev{cpu, r, w}
			windows.CloseHandle(h)
		}
		p.Ports = ports[e.pid]
		sort.Slice(p.Ports, func(i, j int) bool { return p.Ports[i] < p.Ports[j] })
		seen[p.Key] = true
		snap.List = append(snap.List, p)
		snap.ByPID[p.PID] = p
	}
	for k := range s.statics {
		if !seen[k] {
			delete(s.statics, k)
		}
	}
	s.prevs = nextPrev
	link(snap.List)
	snap.Groups = GroupAgents(snap.List, s.self)
	return snap, nil
}

// ErrChanged means the PID now belongs to another process.
var ErrChanged = errors.New("process has exited or its PID was reused")

// Kill terminates one process if it is still the one identified by k.
func Kill(k Key) error {
	if c, ok := creationTime(k.PID); !ok || c.UnixNano() != k.Created {
		return ErrChanged
	}
	return terminate(k.PID)
}

// KillTree terminates p and every descendant, leaves first.
func KillTree(p *Process) error {
	list := append(p.Descendants(), p)
	var errs []error
	for i := len(list) - 1; i >= 0; i-- {
		if err := Kill(list[i].Key); err != nil && !errors.Is(err, ErrChanged) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// Short user name (without DOMAIN\).
func ShortUser(u string) string {
	if i := strings.LastIndexByte(u, '\\'); i >= 0 {
		return u[i+1:]
	}
	return u
}
