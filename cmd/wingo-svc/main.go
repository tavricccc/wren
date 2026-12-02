// wingo-svc is the privileged service behind wingo: CPU temperature
// through PawnIO now, per-process network later.
//
//	wingo-svc install    register and start the service (administrator)
//	wingo-svc uninstall  stop and remove it (administrator)
//	wingo-svc run        serve in the console, for debugging (administrator)
//	wingo-svc read       print one reading from the running service
package main

import (
	"bufio"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"

	wsvc "wingo/internal/svc"
)

const name = "wingo-svc"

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
		err = fmt.Errorf("usage: %s install | uninstall | run | read", name)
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

func install() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	exe, _ = filepath.Abs(exe)
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	if s, err := m.OpenService(name); err == nil {
		s.Close()
		return fmt.Errorf("%s is already installed", name)
	}
	s, err := m.CreateService(name, exe, mgr.Config{
		DisplayName: "wingo sensors",
		Description: "Reads CPU temperature for wingo through PawnIO.",
		StartType:   mgr.StartAutomatic,
	})
	if err != nil {
		return err
	}
	defer s.Close()
	return s.Start()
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
	defer s.Close()
	if st, err := s.Control(svc.Stop); err == nil {
		for i := 0; i < 50 && st.State != svc.Stopped; i++ {
			time.Sleep(100 * time.Millisecond)
			st, _ = s.Query()
		}
	}
	return s.Delete()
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
