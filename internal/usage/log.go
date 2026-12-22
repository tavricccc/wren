package usage

import (
	"sync/atomic"
	"time"
)

// logSkew moves the start of the log by milliseconds, see readLog.
var logSkew atomic.Int64

// readLog reads this PC's messages of the last DashDays days. The engine
// keeps one scan, by the exact time it starts from, for 30 seconds and for
// as long as no log changes: every reader has to ask from the same moment
// to share it, so that is a midnight. fresh skips the kept scan by asking
// from a moment not asked for before.
func readLog(now time.Time, fresh bool) ([]WindowMessage, error) {
	if fresh {
		logSkew.Add(1)
	}
	wu, err := WindowUsageFetch("", logStart(now).UnixMilli()-logSkew.Load(), now.UnixMilli())
	if err != nil {
		return nil, err
	}
	return wu.Messages, nil
}

// logStart is the midnight DashDays days before now.
func logStart(now time.Time) time.Time {
	return time.Date(now.Year(), now.Month(), now.Day()-DashDays, 0, 0, 0, 0, now.Location())
}
