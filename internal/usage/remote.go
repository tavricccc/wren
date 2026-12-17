package usage

import (
	"math"
	"net"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// RemotePeer is a paired device, from tb_remote_peers.
type RemotePeer struct {
	Key   string `json:"producerStatic"` // 64 hex digits
	Label string `json:"nodeLabel"`      // the name the device gave itself
	Host  string `json:"host"`
	Port  int    `json:"port"`
	State string `json:"state"` // active, revoked or expired
}

// PairTarget is where an invitation leads.
type PairTarget struct {
	Host string `json:"host"`
	Port int    `json:"port"`
}

func (t PairTarget) String() string { return net.JoinHostPort(t.Host, strconv.Itoa(t.Port)) }

// PairClaim is a request for access that the other device has yet to approve.
type PairClaim struct {
	Handle int64  `json:"handle"`
	Code   string `json:"sas"` // both devices show it
}

// remoteRow is how a device answered, in tb_*_devices payloads.
type remoteRow struct {
	State          string `json:"state"`
	Reason         string `json:"reason"`
	LastSuccessAt  int64  `json:"lastSuccessAt"`
	CostIncomplete bool   `json:"costIncomplete"`
	ID             string `json:"id"`
}

type remoteGraphPayload struct {
	UsagePayload
	Devices []remoteRow `json:"devices"`
}

type remoteHourlyPayload struct {
	HourlyReport
	Devices []remoteRow `json:"devices"`
}

// answer is the device's row of a payload that asked for one device.
func answer(rows []remoteRow) remoteRow {
	for _, r := range rows {
		if r.ID != "peers" { // the device store itself, when unreadable
			return r
		}
	}
	return remoteRow{State: "unavailable"}
}

// merged reports whether the payload holds the device's usage.
func (r remoteRow) merged() bool {
	return r.State == "fresh" || r.State == "lastGood" || r.State == "stale"
}

// Device is another device whose usage this PC reads.
type Device struct {
	Key            string
	Name           string // its own name, or its address
	Address        string
	Access         string    // active, revoked or expired
	State          string    // how the last read went, "" before the first
	Reason         string    // why it failed
	At             time.Time // when its usage was last read
	CostIncomplete bool      // it lacked prices for some models
	Group          bool      // a member of the group, with its messages instead of totals
	Messages       []WindowMessage
}

// Problem says why the device's usage is missing or old, or "".
func (d Device) Problem() string {
	switch d.Access {
	case "active":
	case "revoked":
		return "已停止分享"
	case "expired":
		return "授權已過期"
	default:
		return "狀態不明"
	}
	if d.State == "" || d.State == "fresh" {
		return ""
	}
	switch d.State {
	case "offline":
		return "離線"
	case "left":
		return "已將這台移出群組"
	case "incompatible":
		return "版本不相容"
	case "overLimit":
		return "資料量超過上限"
	case "invalidReply":
		return "回應無效"
	}
	switch d.Reason {
	case "unreachable", "timeout":
		return "連不上"
	case "busy":
		return "忙碌中，稍後重試"
	case "stopped":
		return "已停止分享"
	}
	return "讀取失敗"
}

func newDevice(p RemotePeer) Device {
	d := Device{Key: p.Key, Address: PairTarget{p.Host, p.Port}.String(), Access: p.State}
	if d.Name = plainText(p.Label); d.Name == "" {
		d.Name = d.Address
	}
	return d
}

// plainText drops the control and bidi characters of another device's text.
func plainText(s string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.In(r, unicode.Cc, unicode.Cf) {
			return -1
		}
		return r
	}, s))
}

// RemoteErrText explains an engine error class of the device calls.
func RemoteErrText(class string) string {
	switch class {
	case "":
		return ""
	case "busy":
		return "Syrtis 正在使用裝置服務，請先關閉它"
	case "unsafeState", "unsafeSocket", "pathTooLong":
		return "裝置服務的資料夾無法安全使用"
	case "unsupported":
		return "用量核心不支援裝置功能"
	case "expired":
		return "邀請已過期，請在另一台重新建立"
	case "rejected":
		return "另一台裝置拒絕了"
	case "transport":
		return "連不上另一台裝置"
	case "invalidOffer":
		return "這不是有效的邀請"
	case "selfPairing":
		return "這是本機的邀請"
	case "offerUnusable", "unauthorized", "revoked":
		return "這個邀請已不能使用"
	case "incompatible":
		return "兩台裝置的版本不相容"
	case "identityChanged":
		return "等待時本機身分已變更，請重新連結"
	case "notRunning":
		return "裝置服務沒有執行"
	case "timezone":
		return "無法判斷系統時區"
	}
	return "發生問題，請再試一次"
}

// remoteMessages turns a device's usage by day and model, and by hour, into
// messages for the dashboard, from the day of from on. The days are exact.
// No report has hours by model, so when several models share hours the split
// between them is a fit to both reports' totals, and marked Estimated.
func remoteMessages(graph *UsagePayload, hourly *HourlyReport, from, now time.Time) []WindowMessage {
	loc := now.Location()
	hours := map[string][]HourlyEntry{}
	for _, h := range hourly.Entries {
		if len(h.Hour) > 10 {
			hours[h.Hour[:10]] = append(hours[h.Hour[:10]], h)
		}
	}
	first := from.In(loc).Format(time.DateOnly)
	var out []WindowMessage
	for _, day := range graph.Contributions {
		if day.Date < first || len(day.Clients) == 0 {
			continue
		}
		var slots []HourlyEntry
		var at []int64
		for _, h := range hours[day.Date] {
			if t, err := time.ParseInLocation("2006-01-02 15:04", h.Hour, loc); err == nil {
				slots = append(slots, h)
				at = append(at, t.UnixMilli())
			}
		}
		if len(slots) == 0 { // the hours are older than the days
			t, err := time.ParseInLocation(time.DateOnly, day.Date, loc)
			if err != nil {
				continue
			}
			t = t.Add(12 * time.Hour)
			if t.After(now) {
				t = now.Truncate(time.Minute)
			}
			slots, at = []HourlyEntry{{}}, []int64{t.UnixMilli()}
		}
		out = append(out, dayMessages(day, slots, at)...)
	}
	return out
}

func dayMessages(day DailyContribution, slots []HourlyEntry, at []int64) []WindowMessage {
	n := len(day.Clients)
	mask := make([][]bool, n)
	perHour := make([]int, len(slots)) // how many rows may be in the hour
	perRow := make([]int, n)
	for i, r := range day.Clients {
		mask[i] = rowHours(r, slots)
		for j, ok := range mask[i] {
			if ok {
				perHour[j]++
				perRow[i]++
			}
		}
	}

	split := func(row func(ClientContribution) float64, hour func(HourlyEntry) float64) [][]float64 {
		rows, cols := make([]float64, n), make([]float64, len(slots))
		for i, r := range day.Clients {
			rows[i] = max(0, row(r))
		}
		for j, h := range slots {
			cols[j] = max(0, hour(h))
		}
		return fitTotals(rows, cols, mask)
	}
	ints := func(row func(ClientContribution) int64, hour func(HourlyEntry) int64) [][]int64 {
		parts := split(func(r ClientContribution) float64 { return float64(row(r)) },
			func(h HourlyEntry) float64 { return float64(hour(h)) })
		whole := make([][]int64, n)
		for i, r := range day.Clients {
			whole[i] = wholeParts(parts[i], max(0, row(r)))
		}
		return whole
	}
	input := ints(func(r ClientContribution) int64 { return r.Tokens.Input }, func(h HourlyEntry) int64 { return h.Input })
	output := ints(func(r ClientContribution) int64 { return r.Tokens.Output }, func(h HourlyEntry) int64 { return h.Output })
	cacheR := ints(func(r ClientContribution) int64 { return r.Tokens.CacheRead }, func(h HourlyEntry) int64 { return h.CacheRead })
	cacheW := ints(func(r ClientContribution) int64 { return r.Tokens.CacheWrite }, func(h HourlyEntry) int64 { return h.CacheWrite })
	reason := ints(func(r ClientContribution) int64 { return r.Tokens.Reasoning }, func(h HourlyEntry) int64 { return h.Reasoning })
	count := ints(func(r ClientContribution) int64 { return int64(r.Messages) }, func(h HourlyEntry) int64 { return int64(h.MessageCount) })
	cost := split(func(r ClientContribution) float64 { return r.Cost }, func(h HourlyEntry) float64 { return h.Cost })

	var out []WindowMessage
	turned := map[string]bool{}
	for i, r := range day.Clients {
		for j := range slots {
			m := WindowMessage{
				Timestamp: at[j], Client: plainText(r.Client), ProviderID: plainText(r.ProviderID), ModelID: plainText(r.ModelID),
				Input: input[i][j], Output: output[i][j], CacheRead: cacheR[i][j], CacheWrite: cacheW[i][j], Reasoning: reason[i][j],
				Cost: cost[i][j], Rollup: true, Count: int(count[i][j]),
				Estimated: perRow[i] > 1 && perHour[j] > 1,
				Unpriced:  r.Cost <= 0,
			}
			if m.Tokens() == 0 && m.Count == 0 && m.Cost == 0 {
				continue
			}
			if !turned[r.Client] { // turns are counted by day and agent only
				turned[r.Client] = true
				m.Turns = int(max(0, day.TurnsByClient[r.Client]))
			}
			out = append(out, m)
		}
	}
	return out
}

// rowHours are the hours a day's row can be in: those that name its agent
// and model, else its agent, else all.
func rowHours(r ClientContribution, slots []HourlyEntry) []bool {
	for _, fits := range []func(HourlyEntry) bool{
		func(h HourlyEntry) bool {
			return slices.Contains(h.Clients, r.Client) && slices.Contains(h.Models, r.ModelID)
		},
		func(h HourlyEntry) bool { return slices.Contains(h.Clients, r.Client) },
	} {
		ok, any := make([]bool, len(slots)), false
		for j, h := range slots {
			ok[j] = fits(h)
			any = any || ok[j]
		}
		if any {
			return ok
		}
	}
	all := make([]bool, len(slots))
	for j := range all {
		all[j] = true
	}
	return all
}

// fitTotals fills the cells mask allows so the rows add up to rows and, as
// far as they can, the columns to cols (iterative proportional fitting).
func fitTotals(rows, cols []float64, mask [][]bool) [][]float64 {
	x := make([][]float64, len(rows))
	for i := range rows {
		x[i] = make([]float64, len(cols))
		sum := 0.0
		for j := range cols {
			if mask[i][j] {
				x[i][j] = cols[j]
				sum += cols[j]
			}
		}
		if sum <= 0 { // its hours count none of this: spread it evenly
			for j := range cols {
				if mask[i][j] {
					x[i][j] = 1
				}
			}
		}
	}
	scaleRows := func() {
		for i := range rows {
			sum := 0.0
			for _, v := range x[i] {
				sum += v
			}
			if sum <= 0 {
				continue
			}
			for j := range cols {
				x[i][j] *= rows[i] / sum
			}
		}
	}
	scaleRows()
	for range 40 {
		for j := range cols {
			sum := 0.0
			for i := range rows {
				sum += x[i][j]
			}
			if sum <= 0 || cols[j] <= 0 {
				continue
			}
			for i := range rows {
				x[i][j] *= cols[j] / sum
			}
		}
		scaleRows()
	}
	return x
}

// wholeParts rounds parts to whole numbers that add up to total.
func wholeParts(parts []float64, total int64) []int64 {
	out := make([]int64, len(parts))
	last := -1
	sum, given := 0.0, int64(0)
	for j, v := range parts {
		if v <= 0 {
			continue
		}
		last = j
		sum += v
		to := min(total, int64(math.Round(sum)))
		out[j] = max(0, to-given)
		given += out[j]
	}
	if last >= 0 {
		out[last] += total - given
	}
	return out
}
