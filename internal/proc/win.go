//go:build windows

package proc

import (
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	ntdll                         = windows.NewLazySystemDLL("ntdll.dll")
	procNtQueryInformationProcess = ntdll.NewProc("NtQueryInformationProcess")
	iphlpapi                      = windows.NewLazySystemDLL("iphlpapi.dll")
	procGetExtendedTcpTable       = iphlpapi.NewProc("GetExtendedTcpTable")
	psapi                         = windows.NewLazySystemDLL("psapi.dll")
	procGetProcessMemoryInfo      = psapi.NewProc("GetProcessMemoryInfo")
	kernel32                      = windows.NewLazySystemDLL("kernel32.dll")
	procGetProcessIoCounters      = kernel32.NewProc("GetProcessIoCounters")
)

const processCommandLineInformation = 60

type unicodeString struct {
	Length        uint16
	MaximumLength uint16
	_             uint32
	Buffer        uintptr
}

// entry is one row of a Toolhelp snapshot.
type entry struct {
	pid, ppid uint32
	exe       string
}

func snapshotEntries() ([]entry, error) {
	h, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(h)
	var pe windows.ProcessEntry32
	pe.Size = uint32(unsafe.Sizeof(pe))
	var out []entry
	for err = windows.Process32First(h, &pe); err == nil; err = windows.Process32Next(h, &pe) {
		out = append(out, entry{pe.ProcessID, pe.ParentProcessID, windows.UTF16ToString(pe.ExeFile[:])})
	}
	return out, nil
}

func open(pid uint32, access uint32) (windows.Handle, error) {
	return windows.OpenProcess(access, false, pid)
}

func filetime(ft windows.Filetime) time.Time { return time.Unix(0, ft.Nanoseconds()) }

// times returns creation time and total CPU time (kernel + user).
func times(h windows.Handle) (created time.Time, cpu time.Duration, ok bool) {
	var c, e, k, u windows.Filetime
	if windows.GetProcessTimes(h, &c, &e, &k, &u) != nil {
		return
	}
	cpu = time.Duration((uint64(k.HighDateTime)<<32|uint64(k.LowDateTime))+(uint64(u.HighDateTime)<<32|uint64(u.LowDateTime))) * 100
	return filetime(c), cpu, true
}

type memCounters struct {
	cb                         uint32
	PageFaultCount             uint32
	PeakWorkingSetSize         uintptr
	WorkingSetSize             uintptr
	QuotaPeakPagedPoolUsage    uintptr
	QuotaPagedPoolUsage        uintptr
	QuotaPeakNonPagedPoolUsage uintptr
	QuotaNonPagedPoolUsage     uintptr
	PagefileUsage              uintptr
	PeakPagefileUsage          uintptr
	PrivateUsage               uintptr
}

// memory returns the private working set approximation Task Manager shows
// ("Memory" column ≈ private bytes in working set); we use PrivateUsage.
func memory(h windows.Handle) uint64 {
	var m memCounters
	m.cb = uint32(unsafe.Sizeof(m))
	r, _, _ := procGetProcessMemoryInfo.Call(uintptr(h), uintptr(unsafe.Pointer(&m)), uintptr(m.cb))
	if r == 0 {
		return 0
	}
	return uint64(m.PrivateUsage)
}

type ioCounters struct {
	ReadOps, WriteOps, OtherOps, ReadBytes, WriteBytes, OtherBytes uint64
}

func io(h windows.Handle) (read, write uint64) {
	var c ioCounters
	r, _, _ := procGetProcessIoCounters.Call(uintptr(h), uintptr(unsafe.Pointer(&c)))
	if r == 0 {
		return 0, 0
	}
	return c.ReadBytes, c.WriteBytes
}

func imagePath(h windows.Handle) string {
	buf := make([]uint16, windows.MAX_LONG_PATH)
	n := uint32(len(buf))
	if windows.QueryFullProcessImageName(h, 0, &buf[0], &n) != nil {
		return ""
	}
	return windows.UTF16ToString(buf[:n])
}

// commandLine works with PROCESS_QUERY_LIMITED_INFORMATION (Windows 8.1+).
func commandLine(h windows.Handle) string {
	var need uint32
	buf := make([]byte, 4096)
	for range 3 {
		st, _, _ := procNtQueryInformationProcess.Call(uintptr(h), processCommandLineInformation,
			uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), uintptr(unsafe.Pointer(&need)))
		if st == 0 {
			us := (*unicodeString)(unsafe.Pointer(&buf[0]))
			if us.Length == 0 || us.Buffer == 0 {
				return ""
			}
			// Buffer points into buf, right after the header.
			off := int(us.Buffer - uintptr(unsafe.Pointer(&buf[0])))
			if off < 0 || off+int(us.Length) > len(buf) {
				return ""
			}
			u := make([]uint16, us.Length/2)
			for i := range u {
				u[i] = uint16(buf[off+2*i]) | uint16(buf[off+2*i+1])<<8
			}
			return windows.UTF16ToString(u)
		}
		if need <= uint32(len(buf)) {
			return ""
		}
		buf = make([]byte, need)
	}
	return ""
}

// workingDir reads RTL_USER_PROCESS_PARAMETERS.CurrentDirectory from the
// target's PEB. Needs PROCESS_VM_READ; 64-bit layout (wingo is amd64 only).
func workingDir(h windows.Handle) string {
	var pbi windows.PROCESS_BASIC_INFORMATION
	var n uint32
	if windows.NtQueryInformationProcess(h, windows.ProcessBasicInformation, unsafe.Pointer(&pbi), uint32(unsafe.Sizeof(pbi)), &n) != nil || pbi.PebBaseAddress == nil {
		return ""
	}
	var params uintptr
	if windows.ReadProcessMemory(h, uintptr(unsafe.Pointer(pbi.PebBaseAddress))+0x20, (*byte)(unsafe.Pointer(&params)), unsafe.Sizeof(params), nil) != nil || params == 0 {
		return ""
	}
	var us unicodeString
	if windows.ReadProcessMemory(h, params+0x38, (*byte)(unsafe.Pointer(&us)), unsafe.Sizeof(us), nil) != nil || us.Length == 0 || us.Length > 0x8000 {
		return ""
	}
	buf := make([]uint16, us.Length/2)
	if windows.ReadProcessMemory(h, us.Buffer, (*byte)(unsafe.Pointer(&buf[0])), uintptr(us.Length), nil) != nil {
		return ""
	}
	s := windows.UTF16ToString(buf)
	if len(s) > 3 && s[len(s)-1] == '\\' {
		s = s[:len(s)-1]
	}
	return s
}

func userName(h windows.Handle) string {
	var tok windows.Token
	if windows.OpenProcessToken(h, windows.TOKEN_QUERY, &tok) != nil {
		return ""
	}
	defer tok.Close()
	u, err := tok.GetTokenUser()
	if err != nil {
		return ""
	}
	acc, _, _, err := u.User.Sid.LookupAccount("")
	if err != nil {
		return ""
	}
	return acc
}

// listeningPorts maps PID → listening TCP ports (IPv4 and IPv6).
func listeningPorts() map[uint32][]uint16 {
	out := map[uint32][]uint16{}
	for _, af := range []uint32{windows.AF_INET, windows.AF_INET6} {
		const tcpTableOwnerPidListener = 3
		var size uint32
		procGetExtendedTcpTable.Call(0, uintptr(unsafe.Pointer(&size)), 0, uintptr(af), tcpTableOwnerPidListener, 0)
		if size == 0 {
			continue
		}
		buf := make([]byte, size+1024)
		size = uint32(len(buf))
		if r, _, _ := procGetExtendedTcpTable.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), 0, uintptr(af), tcpTableOwnerPidListener, 0); r != 0 {
			continue
		}
		count := *(*uint32)(unsafe.Pointer(&buf[0]))
		// MIB_TCPROW_OWNER_PID: state, localAddr, localPort, remoteAddr, remotePort, pid (6×4 bytes)
		// MIB_TCP6ROW_OWNER_PID: localAddr[16], scope, port, remoteAddr[16], scope, port, state, pid (56 bytes)
		rowSize, portOff, pidOff := 24, 8, 20
		if af == windows.AF_INET6 {
			rowSize, portOff, pidOff = 56, 20, 52
		}
		for i := range int(count) {
			row := buf[4+i*rowSize:]
			p := uint16(row[portOff])<<8 | uint16(row[portOff+1])
			pid := *(*uint32)(unsafe.Pointer(&row[pidOff]))
			if !containsPort(out[pid], p) {
				out[pid] = append(out[pid], p)
			}
		}
	}
	return out
}

func containsPort(s []uint16, p uint16) bool {
	for _, x := range s {
		if x == p {
			return true
		}
	}
	return false
}

func terminate(pid uint32) error {
	h, err := open(pid, windows.PROCESS_TERMINATE|windows.PROCESS_QUERY_LIMITED_INFORMATION)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	return windows.TerminateProcess(h, 1)
}

func creationTime(pid uint32) (time.Time, bool) {
	h, err := open(pid, windows.PROCESS_QUERY_LIMITED_INFORMATION)
	if err != nil {
		return time.Time{}, false
	}
	defer windows.CloseHandle(h)
	c, _, ok := times(h)
	return c, ok
}
