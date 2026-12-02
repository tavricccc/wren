// Package sys samples machine-wide metrics: CPU, memory, GPU, network,
// disk and drives, without elevation.
package sys

import (
	"strconv"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	kernel32                 = windows.NewLazySystemDLL("kernel32.dll")
	procGetSystemTimes       = kernel32.NewProc("GetSystemTimes")
	procGlobalMemoryStatusEx = kernel32.NewProc("GlobalMemoryStatusEx")
	procGetDiskFreeSpaceEx   = kernel32.NewProc("GetDiskFreeSpaceExW")
	iphlpapi                 = windows.NewLazySystemDLL("iphlpapi.dll")
	procGetIfTable2          = iphlpapi.NewProc("GetIfTable2")
	procFreeMibTable         = iphlpapi.NewProc("FreeMibTable")
)

// Drive is one fixed volume.
type Drive struct {
	Root        string // C:\
	Label       string
	Kind        string // SSD / HDD / USB / Net
	Used, Total uint64
}

// Stats is one sample of the machine.
type Stats struct {
	At        time.Time
	CPU       float64   // %
	Cores     []float64 // % per logical processor
	CPUMHz    float64   // current effective clock, 0 if unknown
	MemUsed   uint64
	MemTotal  uint64
	GPU       float64 // % (busiest engine type, as Task Manager)
	GPUName   string
	VRAMUsed  uint64
	VRAMTotal uint64
	GPUByPID  map[uint32]float64
	NetDown   float64 // bytes/s
	NetUp     float64
	DiskRead  float64 // bytes/s, physical disks
	DiskWrite float64
	Drives    []Drive
	CPUTemp   float64 // °C, 0 when unknown
	GPUTemp   float64
	GPUPowerW float64
}

// Sampler holds PDH queries and previous counters.
type Sampler struct {
	q                 *pdhQuery
	cores, perf, freq pdhCounter
	diskR, diskW      pdhCounter
	gpuEng, gpuMem    pdhCounter
	idle, kern, user  uint64
	netIn, netOut     uint64
	last              time.Time
	gpuName           string
	vramTotal         uint64
	drives            []Drive
	drivesAt          time.Time
	gpuSensor         interface{ sample() (float64, float64) }
}

func NewSampler() *Sampler {
	s := &Sampler{}
	if q, err := newQuery(); err == nil {
		s.q = q
		s.cores, _ = q.add(`\Processor Information(*)\% Processor Utility`)
		s.perf, _ = q.add(`\Processor Information(_Total)\% Processor Performance`)
		s.freq, _ = q.add(`\Processor Information(_Total)\Processor Frequency`)
		s.diskR, _ = q.add(`\PhysicalDisk(_Total)\Disk Read Bytes/sec`)
		s.diskW, _ = q.add(`\PhysicalDisk(_Total)\Disk Write Bytes/sec`)
		s.gpuEng, _ = q.add(`\GPU Engine(*)\Utilization Percentage`)
		s.gpuMem, _ = q.add(`\GPU Adapter Memory(*)\Dedicated Usage`)
		q.collect()
	}
	s.gpuName, s.vramTotal = gpuInfo()
	if n := openNVML(); n != nil {
		s.gpuSensor = n
	} else if a := openADLX(); a != nil {
		s.gpuSensor = a
	}
	return s
}

func (s *Sampler) Close() {
	if s.q != nil {
		s.q.close()
	}
}

func ft(f windows.Filetime) uint64 { return uint64(f.HighDateTime)<<32 | uint64(f.LowDateTime) }

type memStatusEx struct {
	length, memoryLoad                          uint32
	totalPhys, availPhys, totalPage, availPage  uint64
	totalVirtual, availVirtual, availExtVirtual uint64
}

// Sample reads every metric; rates are zero on the first call.
func (s *Sampler) Sample() Stats {
	now := time.Now()
	st := Stats{At: now, GPUName: s.gpuName, VRAMTotal: s.vramTotal}
	dt := now.Sub(s.last).Seconds()
	first := s.last.IsZero()
	s.last = now

	var idle, kern, user windows.Filetime
	procGetSystemTimes.Call(uintptr(unsafe.Pointer(&idle)), uintptr(unsafe.Pointer(&kern)), uintptr(unsafe.Pointer(&user)))
	i, k, u := ft(idle), ft(kern), ft(user)
	if !first {
		total := (k - s.kern) + (u - s.user)
		if total > 0 {
			st.CPU = clamp(100 * float64(total-(i-s.idle)) / float64(total))
		}
	}
	s.idle, s.kern, s.user = i, k, u

	m := memStatusEx{length: uint32(unsafe.Sizeof(memStatusEx{}))}
	procGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&m)))
	st.MemTotal, st.MemUsed = m.totalPhys, m.totalPhys-m.availPhys

	in, out := netOctets()
	if !first && dt > 0 && in >= s.netIn && out >= s.netOut {
		st.NetDown, st.NetUp = float64(in-s.netIn)/dt, float64(out-s.netOut)/dt
	}
	s.netIn, s.netOut = in, out

	if s.q != nil {
		s.q.collect()
		if !first {
			st.Cores = coreList(s.cores.array())
			if p, ok := s.perf.value(); ok {
				if f, ok := s.freq.value(); ok {
					st.CPUMHz = p / 100 * f
				}
			}
			st.DiskRead, _ = s.diskR.value()
			st.DiskWrite, _ = s.diskW.value()
			st.GPU, st.GPUByPID = gpuUsage(s.gpuEng.array())
			for _, v := range s.gpuMem.array() {
				st.VRAMUsed += uint64(v)
			}
		}
	}
	if s.gpuSensor != nil {
		st.GPUTemp, st.GPUPowerW = s.gpuSensor.sample()
	}
	if now.Sub(s.drivesAt) > 10*time.Second {
		s.drives, s.drivesAt = drives(), now
	}
	st.Drives = s.drives
	return st
}

func clamp(v float64) float64 { return max(0, min(100, v)) }

// coreList orders "0,3" style instances (group,index), skipping totals.
func coreList(m map[string]float64) []float64 {
	type kv struct {
		g, i int
		v    float64
	}
	var l []kv
	for name, v := range m {
		if strings.Contains(name, "_Total") {
			continue
		}
		g, i, ok := strings.Cut(name, ",")
		if !ok {
			continue
		}
		gn, _ := strconv.Atoi(g)
		in, _ := strconv.Atoi(i)
		l = append(l, kv{gn, in, v})
	}
	out := make([]float64, len(l))
	for _, e := range l {
		idx := 0
		for _, o := range l {
			if o.g < e.g || o.g == e.g && o.i < e.i {
				idx++
			}
		}
		out[idx] = clamp(e.v)
	}
	return out
}

// gpuUsage follows Task Manager: per engine type, sum over processes; the
// GPU figure is the busiest type. Per process, the busiest engine type.
// Instance: pid_1234_luid_0x…_phys_0_eng_0_engtype_3D
func gpuUsage(m map[string]float64) (float64, map[uint32]float64) {
	byType := map[string]float64{}
	byPID := map[uint32]map[string]float64{}
	for name, v := range m {
		rest, ok := strings.CutPrefix(name, "pid_")
		if !ok {
			continue
		}
		pidS, rest, _ := strings.Cut(rest, "_")
		pid, _ := strconv.Atoi(pidS)
		_, typ, _ := strings.Cut(rest, "engtype_")
		byType[typ] += v
		if byPID[uint32(pid)] == nil {
			byPID[uint32(pid)] = map[string]float64{}
		}
		byPID[uint32(pid)][typ] += v
	}
	total := 0.0
	for _, v := range byType {
		total = max(total, v)
	}
	out := make(map[uint32]float64, len(byPID))
	for pid, types := range byPID {
		best := 0.0
		for _, v := range types {
			best = max(best, v)
		}
		if best > 0 {
			out[pid] = clamp(best)
		}
	}
	return clamp(total), out
}

// netOctets sums traffic over up, non-loopback, hardware interfaces.
func netOctets() (in, out uint64) {
	var table *byte
	if r, _, _ := procGetIfTable2.Call(uintptr(unsafe.Pointer(&table))); r != 0 || table == nil {
		return
	}
	defer procFreeMibTable.Call(uintptr(unsafe.Pointer(table)))
	n := *(*uint32)(unsafe.Pointer(table))
	const rowSize = 1352 // sizeof(MIB_IF_ROW2)
	for i := range int(n) {
		row := unsafe.Slice((*byte)(unsafe.Add(unsafe.Pointer(table), 8+i*rowSize)), rowSize) // after NumEntries + padding
		typ := *(*uint32)(unsafe.Pointer(&row[1128]))                                         // Type
		hw := row[1152]&0x01 != 0                                                             // InterfaceAndOperStatusFlags.HardwareInterface
		oper := *(*uint32)(unsafe.Pointer(&row[1156]))                                        // OperStatus
		if typ == 24 || !hw || oper != 1 {
			continue
		}
		in += *(*uint64)(unsafe.Pointer(&row[1208]))  // InOctets
		out += *(*uint64)(unsafe.Pointer(&row[1280])) // OutOctets
	}
	return
}

func drives() []Drive {
	var out []Drive
	mask, _ := windows.GetLogicalDrives()
	for i := range 26 {
		if mask&(1<<i) == 0 {
			continue
		}
		root := string(rune('A'+i)) + `:\`
		p, _ := windows.UTF16PtrFromString(root)
		t := windows.GetDriveType(p)
		if t != windows.DRIVE_FIXED && t != windows.DRIVE_REMOVABLE {
			continue
		}
		var free, total, totalFree uint64
		if r, _, _ := procGetDiskFreeSpaceEx.Call(uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&free)), uintptr(unsafe.Pointer(&total)), uintptr(unsafe.Pointer(&totalFree))); r == 0 || total == 0 {
			continue
		}
		label := make([]uint16, 261)
		windows.GetVolumeInformation(p, &label[0], uint32(len(label)), nil, nil, nil, nil, 0)
		kind := "SSD"
		if t == windows.DRIVE_REMOVABLE {
			kind = "USB"
		} else if seekPenalty(root[:2]) {
			kind = "HDD"
		}
		out = append(out, Drive{Root: root[:2], Label: windows.UTF16ToString(label), Kind: kind, Used: total - totalFree, Total: total})
	}
	return out
}

// seekPenalty asks the volume whether it has a seek penalty (spinning disk).
func seekPenalty(vol string) bool {
	p, _ := windows.UTF16PtrFromString(`\\.\` + vol)
	h, err := windows.CreateFile(p, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	// STORAGE_PROPERTY_QUERY{PropertyId: StorageDeviceSeekPenaltyProperty(7), QueryType: 0}
	q := [3]uint32{7, 0, 0}
	var out struct {
		Version, Size     uint32
		IncursSeekPenalty byte
		_                 [3]byte
	}
	var n uint32
	const ioctlStorageQueryProperty = 0x2D1400
	if windows.DeviceIoControl(h, ioctlStorageQueryProperty, (*byte)(unsafe.Pointer(&q)), uint32(unsafe.Sizeof(q)), (*byte)(unsafe.Pointer(&out)), uint32(unsafe.Sizeof(out)), &n, nil) != nil {
		return false
	}
	return out.IncursSeekPenalty != 0
}

// gpuInfo reads the primary display adapter's name and dedicated memory
// from the display class registry key.
func gpuInfo() (string, uint64) {
	const class = `SYSTEM\CurrentControlSet\Control\Class\{4d36e968-e325-11ce-bfc1-08002be10318}`
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, class, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return "", 0
	}
	defer k.Close()
	names, _ := k.ReadSubKeyNames(-1)
	bestName, best := "", uint64(0)
	for _, n := range names {
		sk, err := registry.OpenKey(k, n, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		desc, _, _ := sk.GetStringValue("DriverDesc")
		var mem uint64
		if v, _, err := sk.GetIntegerValue("HardwareInformation.qwMemorySize"); err == nil {
			mem = v
		} else if b, _, err := sk.GetBinaryValue("HardwareInformation.qwMemorySize"); err == nil && len(b) >= 8 {
			mem = *(*uint64)(unsafe.Pointer(&b[0]))
		} else if v, _, err := sk.GetIntegerValue("HardwareInformation.MemorySize"); err == nil {
			mem = v
		}
		sk.Close()
		if desc != "" && mem > best {
			bestName, best = desc, mem
		}
	}
	return bestName, best
}
