package launcher

import (
	"errors"
	"os/exec"
	"strings"
	"syscall"

	"github.com/egoist/mygo"
	"golang.org/x/sys/windows"
)

var (
	user32              = windows.NewLazySystemDLL("user32.dll")
	procLockWorkStation = user32.NewProc("LockWorkStation")
	powrprof            = windows.NewLazySystemDLL("powrprof.dll")
	procSetSuspendState = powrprof.NewProc("SetSuspendState")
)

// Open starts the item. Call it on the main thread.
func Open(it *Item) error {
	switch it.Kind {
	case KindApp:
		return mygo.Shell.LaunchApp(*it.App)
	case KindFile, KindFolder:
		return mygo.Shell.OpenPath(it.Run)
	case KindWeb:
		return mygo.Shell.OpenExternal(it.Run)
	case KindSystem:
		return runSystem(it.Run)
	}
	return errors.New("cannot open")
}

// Reveal shows a file in Explorer.
func Reveal(it *Item) {
	switch {
	case it.Kind == KindFile || it.Kind == KindFolder:
		mygo.Shell.ShowItemInFolder(it.Run)
	case it.Kind == KindApp && strings.Contains(it.App.ID, `\`):
		if p, err := resolveKnownFolderPath(it.App.ID); err == nil {
			mygo.Shell.ShowItemInFolder(p)
		}
	}
}

func runSystem(cmd string) error {
	switch cmd {
	case "power:lock":
		procLockWorkStation.Call()
		return nil
	case "power:sleep":
		procSetSuspendState.Call(0, 0, 0)
		return nil
	case "power:shutdown":
		return hidden("shutdown.exe", "/s", "/t", "0")
	case "power:restart":
		return hidden("shutdown.exe", "/r", "/t", "0")
	case "power:logoff":
		return hidden("shutdown.exe", "/l")
	}
	if strings.Contains(cmd, ":") && !strings.Contains(cmd, `\`) && !strings.HasSuffix(cmd, ".exe") {
		// ms-settings:…, shell:…
		return shellExecute(cmd, "")
	}
	file, args, _ := strings.Cut(cmd, " ")
	return shellExecute(file, args)
}

func hidden(name string, args ...string) error {
	c := exec.Command(name, args...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return c.Start()
}

func shellExecute(file, args string) error {
	verb, _ := windows.UTF16PtrFromString("open")
	f, _ := windows.UTF16PtrFromString(file)
	var a *uint16
	if args != "" {
		a, _ = windows.UTF16PtrFromString(args)
	}
	return windows.ShellExecute(0, verb, f, a, nil, windows.SW_SHOWNORMAL)
}

// resolveKnownFolderPath turns "{GUID}\sub\app.exe" into a real path.
func resolveKnownFolderPath(id string) (string, error) {
	guid, rest, ok := strings.Cut(id, `\`)
	if !ok || !strings.HasPrefix(guid, "{") {
		return id, nil
	}
	g, err := windows.GUIDFromString(guid)
	if err != nil {
		return "", err
	}
	root, err := windows.KnownFolderPath((*windows.KNOWNFOLDERID)(&g), 0)
	if err != nil {
		return "", err
	}
	return root + `\` + rest, nil
}
