package usage

import (
	"sync/atomic"
	"time"
)

// logSkew moves the start of the log by milliseconds, see readLog.
var logSkew atomic.Int64

// logStart is before any agent's log, so a read from it has all messages.
var logStart = time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)

// readLog reads all of this PC's messages. The engine keeps one scan, by the
// exact time it starts from, for 30 seconds and for as long as no log
// changes: every reader has to ask from the same moment to share it. fresh
// skips the kept scan by asking
// from a moment not asked for before.
func readLog(now time.Time, fresh bool) ([]WindowMessage, error) {
	if fresh {
		logSkew.Add(1)
	}
	wu, err := WindowUsageFetch("", logStart.UnixMilli()-logSkew.Load(), now.UnixMilli())
	if err != nil {
		return nil, err
	}
	return wu.Messages, nil
}
