package sys

import (
	"errors"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	pdh                             = windows.NewLazySystemDLL("pdh.dll")
	procPdhOpenQuery                = pdh.NewProc("PdhOpenQueryW")
	procPdhAddEnglishCounter        = pdh.NewProc("PdhAddEnglishCounterW")
	procPdhCollectQueryData         = pdh.NewProc("PdhCollectQueryData")
	procPdhGetFormattedCounterValue = pdh.NewProc("PdhGetFormattedCounterValue")
	procPdhGetFormattedCounterArray = pdh.NewProc("PdhGetFormattedCounterArrayW")
	procPdhCloseQuery               = pdh.NewProc("PdhCloseQuery")
)

const (
	pdhFmtDouble   = 0x00000200
	pdhFmtNoCap100 = 0x00008000
	pdhMoreData    = 0x800007D2
)

type pdhQuery struct{ h uintptr }

type pdhCounter uintptr

func newQuery() (*pdhQuery, error) {
	var h uintptr
	if r, _, _ := procPdhOpenQuery.Call(0, 0, uintptr(unsafe.Pointer(&h))); r != 0 {
		return nil, errors.New("PdhOpenQuery failed")
	}
	return &pdhQuery{h}, nil
}

func (q *pdhQuery) add(path string) (pdhCounter, error) {
	p, _ := windows.UTF16PtrFromString(path)
	var c uintptr
	if r, _, _ := procPdhAddEnglishCounter.Call(q.h, uintptr(unsafe.Pointer(p)), 0, uintptr(unsafe.Pointer(&c))); r != 0 {
		return 0, errors.New("PdhAddEnglishCounter " + path)
	}
	return pdhCounter(c), nil
}

func (q *pdhQuery) collect() { procPdhCollectQueryData.Call(q.h) }

func (q *pdhQuery) close() { procPdhCloseQuery.Call(q.h) }

type fmtValue struct {
	status uint32
	_      uint32
	value  float64
}

func (c pdhCounter) value() (float64, bool) {
	if c == 0 {
		return 0, false
	}
	var v fmtValue
	if r, _, _ := procPdhGetFormattedCounterValue.Call(uintptr(c), pdhFmtDouble|pdhFmtNoCap100, 0, uintptr(unsafe.Pointer(&v))); r != 0 || v.status != 0 {
		return 0, false
	}
	return v.value, true
}

type fmtItem struct {
	name  *uint16
	value fmtValue
}

// array returns instance name → value for a wildcard counter.
func (c pdhCounter) array() map[string]float64 {
	if c == 0 {
		return nil
	}
	var size, count uint32
	r, _, _ := procPdhGetFormattedCounterArray.Call(uintptr(c), pdhFmtDouble|pdhFmtNoCap100, uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&count)), 0)
	if uint32(r) != pdhMoreData || size == 0 {
		return nil
	}
	buf := make([]byte, size)
	r, _, _ = procPdhGetFormattedCounterArray.Call(uintptr(c), pdhFmtDouble|pdhFmtNoCap100, uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&count)), uintptr(unsafe.Pointer(&buf[0])))
	if r != 0 {
		return nil
	}
	items := unsafe.Slice((*fmtItem)(unsafe.Pointer(&buf[0])), count)
	out := make(map[string]float64, count)
	for _, it := range items {
		if it.value.status != 0 {
			continue
		}
		out[windows.UTF16PtrToString(it.name)] = it.value.value
	}
	return out
}
