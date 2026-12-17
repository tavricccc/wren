package svc

import (
	"fmt"
	"os"
	"runtime"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

func testMutexName(t *testing.T) string {
	return fmt.Sprintf(`Global\wren_test_%s_%d`, t.Name(), os.Getpid())
}

func takeAndRelease(t *testing.T, h windows.Handle) {
	t.Helper()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if ev, err := windows.WaitForSingleObject(h, 50); ev != windows.WAIT_OBJECT_0 {
		t.Fatalf("wait: %#x %v", ev, err)
	}
	if err := windows.ReleaseMutex(h); err != nil {
		t.Fatalf("release: %v", err)
	}
}

func TestSharedMutexGrantsEveryone(t *testing.T) {
	h, err := openSharedMutex(testMutexName(t))
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(h)
	takeAndRelease(t, h)

	sd, err := windows.GetSecurityInfo(h, windows.SE_KERNEL_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	if got := sd.String(); got != sharedMutexSDDL {
		t.Errorf("DACL = %s, want %s", got, sharedMutexSDDL)
	}

	again, err := openSharedMutex(testMutexName(t))
	if err != nil {
		t.Fatalf("existing mutex: %v", err)
	}
	defer windows.CloseHandle(again)
	takeAndRelease(t, again)
}

func TestSharedMutexOpensRestrictedOne(t *testing.T) {
	sd, err := windows.SecurityDescriptorFromString("D:(A;;0x100000;;;WD)") // SYNCHRONIZE only
	if err != nil {
		t.Fatal(err)
	}
	sa := &windows.SecurityAttributes{SecurityDescriptor: sd}
	sa.Length = uint32(unsafe.Sizeof(*sa))
	n, _ := windows.UTF16PtrFromString(testMutexName(t))
	owner, err := windows.CreateMutex(sa, false, n)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(owner)

	h, err := openSharedMutex(testMutexName(t))
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(h)
	takeAndRelease(t, h)
}
