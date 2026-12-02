package svc

import (
	"bufio"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"golang.org/x/sys/windows"
)

// Only SYSTEM and administrators get full access; signed-in users may
// read and write requests.
const pipeSDDL = "D:P(A;;GA;;;SY)(A;;GA;;;BA)(A;;GRGW;;;AU)"

// Serve answers on the pipe until the process ends.
func Serve(s *Sensors) error {
	sd, err := windows.SecurityDescriptorFromString(pipeSDDL)
	if err != nil {
		return err
	}
	sa := &windows.SecurityAttributes{Length: 24, SecurityDescriptor: sd}
	name, _ := windows.UTF16PtrFromString(PipeName)
	for {
		h, err := windows.CreateNamedPipe(name, windows.PIPE_ACCESS_DUPLEX,
			windows.PIPE_TYPE_BYTE|windows.PIPE_READMODE_BYTE|windows.PIPE_WAIT|windows.PIPE_REJECT_REMOTE_CLIENTS,
			windows.PIPE_UNLIMITED_INSTANCES, 4096, 4096, 0, sa)
		if err != nil {
			return err
		}
		if err := windows.ConnectNamedPipe(h, nil); err != nil && !errors.Is(err, windows.ERROR_PIPE_CONNECTED) {
			windows.CloseHandle(h)
			continue
		}
		go answer(h, s)
	}
}

func answer(h windows.Handle, s *Sensors) {
	f := os.NewFile(uintptr(h), "pipe")
	defer f.Close()
	defer windows.DisconnectNamedPipe(h)
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 256), 256)
	for sc.Scan() {
		var out any
		switch strings.TrimSpace(sc.Text()) {
		case "sensors":
			out = s.Read()
		default:
			out = Reading{Err: "unknown request"}
		}
		b, _ := json.Marshal(out)
		if _, err := f.Write(append(b, '\n')); err != nil {
			return
		}
	}
}

// Client polls the service in the background; Latest never blocks.
type Client struct {
	latest atomic.Pointer[Reading]
}

// NewClient starts polling every interval.
func NewClient(interval time.Duration) *Client {
	c := &Client{}
	go c.loop(interval)
	return c
}

// Latest is the last good reading, or nil when the service isn't there.
func (c *Client) Latest() *Reading { return c.latest.Load() }

func (c *Client) loop(interval time.Duration) {
	name, _ := windows.UTF16PtrFromString(PipeName)
	for {
		c.session(name, interval)
		c.latest.Store(nil)
		time.Sleep(5 * time.Second) // service missing or restarted
	}
}

// session keeps one connection open while the service answers.
func (c *Client) session(name *uint16, interval time.Duration) {
	h, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		return
	}
	f := os.NewFile(uintptr(h), "pipe")
	defer f.Close()
	sc := bufio.NewScanner(f)
	for {
		if _, err := f.Write([]byte("sensors\n")); err != nil || !sc.Scan() {
			return
		}
		var r Reading
		if json.Unmarshal(sc.Bytes(), &r) != nil {
			return
		}
		c.latest.Store(&r)
		time.Sleep(interval)
	}
}
