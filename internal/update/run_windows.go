package update

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"

	"golang.org/x/sys/windows"
)

// The installer ends a running Wren with all its child processes, itself
// included if Wren started it, so a helper waits for Wren to quit first.
// Wren opens again whether or not the installation worked.
const script = `Wait-Process -Id $env:WREN_PID -ErrorAction SilentlyContinue
try { (Start-Process -FilePath $env:WREN_SETUP -ArgumentList '/S' -PassThru).WaitForExit() } catch {}
Start-Process -FilePath $env:WREN_EXE`

func runAfterExit(setup string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	sys, err := windows.GetSystemDirectory()
	if err != nil {
		return err
	}
	cmd := exec.Command(filepath.Join(sys, `WindowsPowerShell\v1.0\powershell.exe`), "-NoProfile", "-NonInteractive", "-Command", script)
	cmd.Dir = sys // not the folder that is replaced
	cmd.Env = append(os.Environ(), "WREN_PID="+strconv.Itoa(os.Getpid()), "WREN_SETUP="+setup, "WREN_EXE="+exe)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
