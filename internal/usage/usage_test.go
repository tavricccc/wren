package usage

import (
	"testing"
	"time"
)

func TestSmokeFFI(t *testing.T) {
	if !Available() {
		t.Skip("tb_core_ffi.dll not available")
	}
	t.Logf("loaded DLL: %s", DLLPath())

	probe, err := Probe()
	if err != nil {
		t.Fatalf("Probe: %v", err)
	}
	t.Logf("Probe: ok=%v messages=%d", probe.OK, probe.Messages)

	now := time.Now()
	for _, fresh := range []bool{false, false, true} {
		start := time.Now()
		msgs, err := readLog(now, fresh)
		if err != nil {
			t.Fatalf("readLog(fresh=%v): %v", fresh, err)
		}
		t.Logf("readLog(fresh=%v): %d messages in %v", fresh, len(msgs), time.Since(start).Round(time.Millisecond))
	}

	reason, err := ValidateClaudeConfigDir(`relative\path`, nil)
	if err != nil {
		t.Fatalf("ValidateClaudeConfigDir: %v", err)
	}
	if reason == "" {
		t.Fatalf("expected rejection for relative path, got accepted")
	}
	t.Logf("ValidateClaudeConfigDir(relative): %s (%s)", reason, ClaudeDirReasonText(reason))
}

// The log is only wanted while the usage page shows, and kept until the
// popup closes.
func TestSetShown(t *testing.T) {
	s := NewService(DataConfig{}, nil)
	s.SetShown(true, false)
	if s.wantLog {
		t.Fatal("opening the popup on another page wants the log")
	}
	s.SetShown(true, true)
	if !s.wantLog {
		t.Fatal("the usage page does not want the log")
	}

	s.wantLog = false // as if it was read
	s.snap.Messages, s.snap.MessagesAt = []WindowMessage{{}}, time.Now()
	s.SetShown(true, false)
	s.SetShown(true, true)
	if s.wantLog || s.Snapshot().Messages == nil {
		t.Fatal("going to another page and back soon reads the log again")
	}

	s.SetShown(false, false)
	if sn := s.Snapshot(); sn.Messages != nil || !sn.MessagesAt.IsZero() {
		t.Fatal("the closed popup keeps the log")
	}

	s.RefreshNow()
	if s.Snapshot().Refreshing {
		t.Fatal("refreshing with the page closed never ends")
	}
}
