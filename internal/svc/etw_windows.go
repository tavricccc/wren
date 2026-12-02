package svc

import (
	"errors"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// netTrace counts bytes each process sends and receives, from the
// Microsoft-Windows-Kernel-Network ETW provider on a real-time session.
type netTrace struct {
	mu    sync.Mutex
	bytes map[uint32]*netCount
}

type netCount struct {
	Sent, Recv uint64
	seen       time.Time
}

var (
	advapi32            = windows.NewLazySystemDLL("advapi32.dll")
	procStartTraceW     = advapi32.NewProc("StartTraceW")
	procControlTraceW   = advapi32.NewProc("ControlTraceW")
	procEnableTraceEx2  = advapi32.NewProc("EnableTraceEx2")
	procOpenTraceW      = advapi32.NewProc("OpenTraceW")
	procProcessTrace    = advapi32.NewProc("ProcessTrace")
	procCloseTrace      = advapi32.NewProc("CloseTrace")
	kernelNetwork       = windows.GUID{Data1: 0x7DD42A49, Data2: 0x5329, Data3: 0x4832, Data4: [8]byte{0x8D, 0xFD, 0x43, 0xD9, 0x79, 0x15, 0x3A, 0x88}}
	theNet              *netTrace // the callback has no context argument to use
	eventRecordCallback = syscall.NewCallback(onEvent)
)

const (
	sessionName = "wingo-net"

	propsSize   = 120 // EVENT_TRACE_PROPERTIES
	logfileSize = 448 // EVENT_TRACE_LOGFILEW

	wnodeFlagTracedGUID    = 0x00020000
	eventTraceRealTime     = 0x00000100
	controlStop            = 1
	enableProvider         = 1
	processModeRealTime    = 0x00000100
	processModeEventRecord = 0x10000000
	keywordIPv4            = 0x10
	keywordIPv6            = 0x20
)

// eventRecord is the start of EVENT_RECORD.
type eventRecord struct {
	_        [40]byte
	id       uint16 // EventDescriptor.Id
	_        [44]byte
	userLen  uint16 // UserDataLength, at 86
	_        [8]byte
	userData unsafe.Pointer // at 96
}

func props() []byte {
	name, _ := windows.UTF16FromString(sessionName)
	b := make([]byte, propsSize+len(name)*2)
	put32 := func(off int, v uint32) { *(*uint32)(unsafe.Pointer(&b[off])) = v }
	put32(0, uint32(len(b)))       // Wnode.BufferSize
	put32(40, 1)                   // Wnode.ClientContext: QPC
	put32(44, wnodeFlagTracedGUID) // Wnode.Flags
	put32(64, eventTraceRealTime)  // LogFileMode
	put32(68, 1)                   // FlushTimer, seconds
	put32(116, propsSize)          // LoggerNameOffset
	return b
}

// startNetTrace starts the session and a goroutine that consumes it.
func startNetTrace() (*netTrace, error) {
	name, _ := windows.UTF16PtrFromString(sessionName)
	// a session outlives a crashed service: stop any left over
	p := props()
	procControlTraceW.Call(0, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&p[0])), controlStop)

	p = props()
	var session uint64
	if r, _, _ := procStartTraceW.Call(uintptr(unsafe.Pointer(&session)), uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&p[0]))); r != 0 {
		return nil, windows.Errno(r)
	}
	if r, _, _ := procEnableTraceEx2.Call(uintptr(session), uintptr(unsafe.Pointer(&kernelNetwork)), enableProvider,
		4 /* TRACE_LEVEL_INFORMATION */, keywordIPv4|keywordIPv6, 0, 0, 0); r != 0 {
		return nil, windows.Errno(r)
	}
	lf := make([]byte, logfileSize)
	*(*unsafe.Pointer)(unsafe.Pointer(&lf[8])) = unsafe.Pointer(name)                  // LoggerName
	*(*uint32)(unsafe.Pointer(&lf[28])) = processModeRealTime | processModeEventRecord // ProcessTraceMode
	*(*uintptr)(unsafe.Pointer(&lf[424])) = eventRecordCallback                        // EventRecordCallback
	h, _, _ := procOpenTraceW.Call(uintptr(unsafe.Pointer(&lf[0])))
	if h == ^uintptr(0) {
		return nil, errors.New("OpenTrace failed")
	}
	t := &netTrace{bytes: map[uint32]*netCount{}}
	theNet = t
	go func() {
		runtime.LockOSThread()
		handle := uint64(h)
		procProcessTrace.Call(uintptr(unsafe.Pointer(&handle)), 1, 0, 0) // until the session stops
		procCloseTrace.Call(h)
	}()
	runtime.KeepAlive(name)
	return t, nil
}

// Send and receive events of TCP and UDP over IPv4 and IPv6; their
// payload starts with the process ID and the size.
func onEvent(r *eventRecord) uintptr {
	var send bool
	switch r.id {
	case 10, 26, 42, 58:
		send = true
	case 11, 27, 43, 59:
	default:
		return 0
	}
	if r.userLen < 8 || r.userData == nil || theNet == nil {
		return 0
	}
	pid := *(*uint32)(r.userData)
	size := uint64(*(*uint32)(unsafe.Add(r.userData, 4)))
	t := theNet
	t.mu.Lock()
	c := t.bytes[pid]
	if c == nil {
		c = &netCount{}
		t.bytes[pid] = c
	}
	if send {
		c.Sent += size
	} else {
		c.Recv += size
	}
	c.seen = time.Now()
	t.mu.Unlock()
	return 0
}

// totals copies the running byte counts and forgets quiet processes.
func (t *netTrace) totals() map[uint32][2]uint64 {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := make(map[uint32][2]uint64, len(t.bytes))
	for pid, c := range t.bytes {
		if time.Since(c.seen) > 2*time.Minute {
			delete(t.bytes, pid)
			continue
		}
		out[pid] = [2]uint64{c.Sent, c.Recv}
	}
	return out
}
