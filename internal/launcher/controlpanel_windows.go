package launcher

import (
	"cmp"
	"fmt"
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// controlItem is a page or task of the Control Panel, as Windows lists it in
// the user's language.
type controlItem struct {
	name     string
	path     string // the shell item, ::{…}\…
	group    string // the page a task belongs to
	keywords []string
	task     bool
}

// The folders listed: the Control Panel's pages, then its tasks, such as
// "View advanced system settings".
const (
	controlPagesFolder = "::{21EC2020-3AEA-1069-A2DD-08002B30309D}"
	controlTasksFolder = "::{ED7BA470-8E54-465E-825C-99712043E01C}"
)

var (
	shell32                         = windows.NewLazySystemDLL("shell32.dll")
	procSHCreateItemFromParsingName = shell32.NewProc("SHCreateItemFromParsingName")
	summaryFormat                   = windows.GUID{Data1: 0xf29f85e0, Data2: 0x4ff9, Data3: 0x1068, Data4: [8]byte{0xab, 0x91, 0x08, 0x00, 0x2b, 0x27, 0xb3, 0xd9}}

	bhidEnumItems      = windows.GUID{Data1: 0x94f60519, Data2: 0x2850, Data3: 0x4924, Data4: [8]byte{0xaa, 0x5a, 0xd1, 0x5e, 0x84, 0x86, 0x80, 0x39}}
	iidIEnumShellItems = windows.GUID{Data1: 0x70629033, Data2: 0xe363, Data3: 0x4a28, Data4: [8]byte{0xa5, 0x67, 0x0d, 0xb7, 0x80, 0x06, 0xe6, 0xd7}}
	iidIShellItem2     = windows.GUID{Data1: 0x7e9fb0d3, Data2: 0x919f, Data3: 0x4307, Data4: [8]byte{0xab, 0x2e, 0x9b, 0x18, 0x60, 0x31, 0x0c, 0x93}}
)

type propertyKey struct {
	format windows.GUID
	id     uint32
}

var (
	pkeyKeywords        = propertyKey{summaryFormat, 5}
	pkeyApplicationName = propertyKey{summaryFormat, 18}
)

// Slots of the methods used, in their interfaces' tables.
const (
	comQueryInterface  = 0
	comReleaseSlot     = 2
	itemBindToHandler  = 3
	itemGetDisplayName = 5
	item2GetString     = 17
	enumNext           = 3

	displayNormal  = 0
	displayParsing = 0x80028000 // SIGDN_DESKTOPABSOLUTEPARSING
)

// inApartment runs fn on a thread with COM.
func inApartment(fn func() error) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED); err == nil || err == syscall.Errno(windows.S_FALSE) {
		defer windows.CoUninitialize()
	}
	return fn()
}

// controlItems lists the Control Panel's pages, then its tasks.
func controlItems() ([]controlItem, error) {
	var out []controlItem
	err := inApartment(func() error {
		for _, folder := range []string{controlPagesFolder, controlTasksFolder} {
			err := eachItem(folder, func(item unsafe.Pointer) bool {
				c := controlItem{name: displayName(item, displayNormal), path: displayName(item, displayParsing), task: folder == controlTasksFolder}
				var item2 unsafe.Pointer
				if r := comCall(item, comQueryInterface, uintptr(unsafe.Pointer(&iidIShellItem2)), uintptr(unsafe.Pointer(&item2))); int32(r) >= 0 {
					c.group = itemString(item2, &pkeyApplicationName)
					c.keywords = splitKeywords(itemString(item2, &pkeyKeywords))
					comCall(item2, comReleaseSlot)
				}
				if c.name != "" && strings.HasPrefix(c.path, "::") {
					out = append(out, c)
				}
				return true
			})
			if err != nil {
				return err
			}
		}
		return nil
	})
	return out, err
}

// eachItem calls fn with the shell items in folder until it returns false.
func eachItem(folder string, fn func(item unsafe.Pointer) bool) error {
	path, err := windows.UTF16PtrFromString("shell:" + folder)
	if err != nil {
		return err
	}
	var dir, enum unsafe.Pointer
	r, _, _ := procSHCreateItemFromParsingName.Call(uintptr(unsafe.Pointer(path)), 0, uintptr(unsafe.Pointer(&iidIShellItem2)), uintptr(unsafe.Pointer(&dir)))
	if int32(r) < 0 {
		return fmt.Errorf("control panel: %s: %#x", folder, uint32(r))
	}
	defer comCall(dir, comReleaseSlot)
	if r := comCall(dir, itemBindToHandler, 0, uintptr(unsafe.Pointer(&bhidEnumItems)), uintptr(unsafe.Pointer(&iidIEnumShellItems)), uintptr(unsafe.Pointer(&enum))); int32(r) < 0 {
		return fmt.Errorf("control panel: listing %s: %#x", folder, uint32(r))
	}
	defer comCall(enum, comReleaseSlot)
	for more := true; more; {
		var item unsafe.Pointer
		if r := comCall(enum, enumNext, 1, uintptr(unsafe.Pointer(&item)), 0); r != 0 || item == nil {
			break
		}
		more = fn(item)
		comCall(item, comReleaseSlot)
	}
	return nil
}

func splitKeywords(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return r == ';' || r == ' ' })
}

func displayName(item unsafe.Pointer, form uintptr) string {
	var s *uint16
	if r := comCall(item, itemGetDisplayName, form, uintptr(unsafe.Pointer(&s))); int32(r) < 0 {
		return ""
	}
	return takeString(s)
}

func itemString(item2 unsafe.Pointer, key *propertyKey) string {
	var s *uint16
	if r := comCall(item2, item2GetString, uintptr(unsafe.Pointer(key)), uintptr(unsafe.Pointer(&s))); int32(r) < 0 {
		return ""
	}
	return takeString(s)
}

// takeString copies a string COM allocated, and frees it.
func takeString(s *uint16) string {
	if s == nil {
		return ""
	}
	defer windows.CoTaskMemFree(unsafe.Pointer(s))
	return windows.UTF16PtrToString(s)
}

func comCall(obj unsafe.Pointer, slot int, args ...uintptr) uintptr {
	table := *(*unsafe.Pointer)(obj)
	fn := *(*uintptr)(unsafe.Add(table, uintptr(slot)*unsafe.Sizeof(uintptr(0))))
	r, _, _ := syscall.SyscallN(fn, append([]uintptr{uintptr(obj)}, args...)...)
	return r
}

var (
	procSHGetIDListFromObject = shell32.NewProc("SHGetIDListFromObject")
	procShellExecuteExW       = shell32.NewProc("ShellExecuteExW")
)

// shellExecuteInfo is SHELLEXECUTEINFOW.
type shellExecuteInfo struct {
	size                              uint32
	mask                              uint32
	hwnd                              uintptr
	verb, file, parameters, directory *uint16
	show                              int32
	instApp                           uintptr
	idList                            unsafe.Pointer
	class                             *uint16
	keyClass                          uintptr
	hotKey                            uint32
	icon, process                     uintptr
}

// openControlItem opens a Control Panel page or task by its path. A task's
// path is only a name: the shell cannot parse it back, so the task is found
// in its folder again and opened by its ID list.
func openControlItem(path string) error {
	folder := controlPagesFolder
	if strings.Contains(path, controlTasksFolder) {
		folder = controlTasksFolder
	}
	return inApartment(func() error {
		opened := fmt.Errorf("control panel: no item %s", path)
		err := eachItem(folder, func(item unsafe.Pointer) bool {
			if displayName(item, displayParsing) != path {
				return true
			}
			opened = executeItem(item)
			return false
		})
		return cmp.Or(err, opened)
	})
}

// executeItem does what a double click on a shell item does.
func executeItem(item unsafe.Pointer) error {
	var idList unsafe.Pointer
	if r, _, _ := procSHGetIDListFromObject.Call(uintptr(item), uintptr(unsafe.Pointer(&idList))); int32(r) < 0 {
		return fmt.Errorf("ID list of a shell item: %#x", uint32(r))
	}
	defer windows.CoTaskMemFree(idList)
	const (
		maskInvokeIDList = 0xC
		maskNoAsync      = 0x100 // this thread's apartment ends right after
	)
	info := shellExecuteInfo{mask: maskInvokeIDList | maskNoAsync, idList: idList, show: windows.SW_SHOWNORMAL}
	info.size = uint32(unsafe.Sizeof(info))
	if ok, _, err := procShellExecuteExW.Call(uintptr(unsafe.Pointer(&info))); ok == 0 {
		return err
	}
	return nil
}
