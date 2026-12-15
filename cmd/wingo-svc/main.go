// wren-svc is the privileged service behind Wren: CPU temperature
// through PawnIO and per-process network traffic through ETW.
//
//	wren-svc setup      install PawnIO when missing, then install (administrator)
//	wren-svc install    copy itself to Program Files, register and start
//	                    the service, or update the one installed (administrator)
//	wren-svc uninstall  stop and remove it (administrator)
//	wren-svc run        serve in the console, for debugging (administrator)
//	wren-svc read       print one reading from the running service
package main

import (
	"bufio"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"

	wsvc "wingo/internal/svc"
)

const name = "wren-svc"

func main() {
	if inService, err := svc.IsWindowsService(); err == nil && inService {
		if err := svc.Run(name, handler{}); err != nil {
			log.Fatal(err)
		}
		return
	}
	cmd := ""
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	var err error
	switch cmd {
	case "setup":
		if err = ensurePawnIO(); err == nil {
			err = install()
		}
	case "install":
		err = install()
	case "uninstall":
		err = uninstall()
	case "run":
		s := wsvc.NewSensors()
		fmt.Printf("%+v\n", s.Read())
		err = wsvc.Serve(s)
	case "read":
		err = read()
	default:
		err = fmt.Errorf("usage: %s setup | install | uninstall | run | read", name)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

type handler struct{}

func (handler) Execute(_ []string, req <-chan svc.ChangeRequest, st chan<- svc.Status) (bool, uint32) {
	st <- svc.Status{State: svc.StartPending}
	s := wsvc.NewSensors()
	errc := make(chan error, 1)
	go func() { errc <- wsvc.Serve(s) }()
	st <- svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}
	for {
		select {
		case err := <-errc:
			log.Print(err)
			return true, 1
		case r := <-req:
			switch r.Cmd {
			case svc.Interrogate:
				st <- r.CurrentStatus
			case svc.Stop, svc.Shutdown:
				st <- svc.Status{State: svc.StopPending}
				return false, 0
			}
		}
	}
}

// home is where the service runs from: a folder only administrators can
// write, since the service runs as LocalSystem.
func home() string { return filepath.Join(os.Getenv("ProgramFiles"), "Wren") }

func removeLegacyService(m *mgr.Mgr) {
	if s, err := m.OpenService("wingo-svc"); err == nil {
		stop(s)
		_ = s.Delete()
		s.Close()
	}
	_ = os.RemoveAll(filepath.Join(os.Getenv("ProgramFiles"), "wingo"))
}

func install() error {
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	removeLegacyService(m)
	cfg := mgr.Config{
		DisplayName: "Wren sensors",
		Description: "Reads CPU temperature and per-process network traffic for Wren.",
		StartType:   mgr.StartAutomatic,
	}
	if s, err := m.OpenService(name); err == nil {
		// an update: stop it, replace the binary, start it again
		defer s.Close()
		stop(s)
		exe, err := place()
		if err != nil {
			return err
		}
		c, err := s.Config()
		if err != nil {
			return err
		}
		c.BinaryPathName, c.DisplayName, c.Description, c.StartType = exe, cfg.DisplayName, cfg.Description, cfg.StartType
		if err := s.UpdateConfig(c); err != nil {
			return err
		}
		return s.Start()
	}
	exe, err := place()
	if err != nil {
		return err
	}
	s, err := m.CreateService(name, exe, cfg)
	if err != nil {
		return err
	}
	defer s.Close()
	return s.Start()
}

// place copies this executable into home, unless it runs from there, and
// returns the copy's path.
func place() (string, error) {
	src, err := os.Executable()
	if err != nil {
		return "", err
	}
	dst := filepath.Join(home(), name+".exe")
	if a, _ := filepath.Abs(src); strings.EqualFold(a, dst) {
		return dst, nil
	}
	if err := os.MkdirAll(home(), 0o755); err != nil {
		return "", err
	}
	b, err := os.ReadFile(src)
	if err != nil {
		return "", err
	}
	tmp := dst + ".tmp"
	if err := os.WriteFile(tmp, b, 0o755); err != nil {
		return "", err
	}
	return dst, os.Rename(tmp, dst)
}

// stop asks the service to stop and waits for it, up to five seconds.
func stop(s *mgr.Service) {
	st, err := s.Control(svc.Stop)
	if err != nil {
		return
	}
	for i := 0; i < 50 && st.State != svc.Stopped; i++ {
		time.Sleep(100 * time.Millisecond)
		st, _ = s.Query()
	}
}

func uninstall() error {
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	s, err := m.OpenService(name)
	if err != nil {
		return err
	}
	stop(s)
	err = s.Delete()
	s.Close()
	if err != nil {
		return err
	}
	// the copy in home, unless this is it
	if self, _ := os.Executable(); !strings.EqualFold(filepath.Dir(self), home()) {
		return os.RemoveAll(home())
	}
	return nil
}

// ensurePawnIO installs the PawnIO driver with winget when it is missing.
func ensurePawnIO() error {
	if _, err := os.Stat(filepath.Join(os.Getenv("ProgramFiles"), "PawnIO", "PawnIOLib.dll")); err == nil {
		return nil
	}
	cmd := exec.Command("winget", "install", "--id", "namazso.PawnIO", "--exact", "--silent",
		"--accept-package-agreements", "--accept-source-agreements", "--disable-interactivity")
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("installing PawnIO: %w", err)
	}
	return nil
}

func read() error {
	p, _ := windows.UTF16PtrFromString(wsvc.PipeName)
	h, err := windows.CreateFile(p, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		return fmt.Errorf("%s not reachable: %w", name, err)
	}
	f := os.NewFile(uintptr(h), "pipe")
	defer f.Close()
	if _, err := f.Write([]byte("sensors\n")); err != nil {
		return err
	}
	line, err := bufio.NewReader(f).ReadString('\n')
	fmt.Print(line)
	return err
}
