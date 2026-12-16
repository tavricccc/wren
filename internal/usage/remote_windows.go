package usage

import (
	"encoding/json"
	"errors"
	"fmt"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The receiving half of the engine's device sharing: pairing with another
// device that shares its usage, and reading that usage. Wren does not share
// this PC's; that is done in Syrtis. The engine keeps one store per user, so
// the paired devices are the same in Syrtis and Wren, and only one of them
// can have it open ("busy"). Every call blocks: keep them off the UI thread.

// remoteCall calls a tb_remote_* or tb_*_devices export. Its errors are the
// engine's fixed class strings, see RemoteErrText.
func remoteCall[T any](name string, args ...uintptr) (T, error) {
	var zero T
	if err := initDLL(); err != nil {
		return zero, err
	}
	proc := dll.NewProc(name)
	if proc.Find() != nil {
		return zero, errors.New("unsupported") // an older engine
	}
	r, _, _ := proc.Call(args...)
	return decodeEnvelope[T](takeCString(r))
}

// RemoteStart opens the device store. It is a no-op while open.
func RemoteStart() error {
	_, err := remoteCall[json.RawMessage]("tb_remote_start", 0)
	return err
}

// RemoteStop closes the device store.
func RemoteStop() error {
	_, err := remoteCall[json.RawMessage]("tb_remote_stop")
	return err
}

// RemotePeers lists the devices whose usage this PC can read.
func RemotePeers() ([]RemotePeer, error) {
	return remoteCall[[]RemotePeer]("tb_remote_peers")
}

// RemotePeerRemove forgets a device and the usage kept from it.
func RemotePeerRemove(key string) error {
	b, p := cstrNonNull(key)
	_, err := remoteCall[json.RawMessage]("tb_remote_peer_remove", p)
	runtime.KeepAlive(b)
	return err
}

// PairDestination reads where an invitation leads, without connecting.
// The invitation is a secret: never log it.
func PairDestination(invite string) (PairTarget, error) {
	b, p := cstrNonNull(invite)
	t, err := remoteCall[PairTarget]("tb_remote_pair_destination", p)
	runtime.KeepAlive(b)
	return t, err
}

// PairClaimInvite connects to the invitation's device and asks for access.
func PairClaimInvite(invite string) (PairClaim, error) {
	b, p := cstrNonNull(invite)
	c, err := remoteCall[PairClaim]("tb_remote_pair_claim", p)
	runtime.KeepAlive(b)
	return c, err
}

// PairPoll waits, up to 16 minutes, for the other device's approval and
// returns the device's key.
func PairPoll(handle int64) (string, error) {
	r, err := remoteCall[struct {
		ProducerStatic string `json:"producerStatic"`
	}]("tb_remote_pair_poll", uintptr(handle))
	return r.ProducerStatic, err
}

// remoteGraph reads one device's usage by day, for its last 370 days.
func remoteGraph(key, timezone string) (*remoteGraphPayload, error) {
	return devicePage[remoteGraphPayload](key, timezone, func(devs, tz, mode uintptr) (remoteGraphPayload, error) {
		return remoteCall[remoteGraphPayload]("tb_graph_devices", 0, devs, tz, mode)
	})
}

// remoteHourly reads one device's usage by hour.
func remoteHourly(key, timezone string) (*remoteHourlyPayload, error) {
	return devicePage[remoteHourlyPayload](key, timezone, func(devs, tz, mode uintptr) (remoteHourlyPayload, error) {
		return remoteCall[remoteHourlyPayload]("tb_hourly_report_devices", 0, 0, devs, tz, mode)
	})
}

func devicePage[T any](key, timezone string, call func(devs, tz, mode uintptr) (T, error)) (*T, error) {
	sel, err := json.Marshal(map[string]any{"local": false, "peers": []string{key}})
	if err != nil {
		return nil, err
	}
	db, dp := cstrNonNull(string(sel))
	tb, tp := cstrNonNull(timezone)
	mb, mp := cstrNonNull("refresh")
	out, err := call(dp, tp, mp)
	runtime.KeepAlive(db)
	runtime.KeepAlive(tb)
	runtime.KeepAlive(mb)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// localTimezone is this PC's IANA time zone, which Go does not know on
// Windows; the system's ICU does.
func localTimezone() (string, error) {
	proc := windows.NewLazySystemDLL("icu.dll").NewProc("ucal_getDefaultTimeZone")
	if err := proc.Find(); err != nil {
		return "", err
	}
	var buf [128]uint16
	var status int32
	n, _, _ := proc.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), uintptr(unsafe.Pointer(&status)))
	if status > 0 || int32(n) <= 0 || int(int32(n)) >= len(buf) {
		return "", fmt.Errorf("icu time zone: status %d", status)
	}
	id := windows.UTF16ToString(buf[:n])
	if id == "Etc/Unknown" {
		return "", errors.New("icu time zone: unknown")
	}
	return id, nil
}
