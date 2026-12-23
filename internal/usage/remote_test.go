package usage

import (
	"encoding/json"
	"math"
	"testing"
	"time"
)

func TestRemoteMessages(t *testing.T) {
	loc := time.FixedZone("TW", 8*3600)
	now := time.Date(2026, 12, 13, 15, 30, 0, 0, loc)
	row := func(client, model string, in, out int64, cost float64, msgs int) ClientContribution {
		return ClientContribution{Client: client, ProviderID: "p", ModelID: model, Tokens: TokenBreakdown{Input: in, Output: out}, Cost: cost, Messages: msgs}
	}
	graph := &UsagePayload{Contributions: []DailyContribution{
		{Date: "2026-10-01", Clients: []ClientContribution{row("claude", "old", 1, 1, 1, 1)}}, // before the period
		{Date: "2026-12-12", Clients: []ClientContribution{row("codex", "gpt", 50, 0, 0, 3)}}, // no hours
		{
			Date:          "2026-12-13",
			TurnsByClient: map[string]int64{"claude": 4, "codex": 2},
			Clients: []ClientContribution{
				row("claude", "opus", 70, 31, 3, 7),
				row("claude", "haiku", 10, 3, 0.3, 2),
				row("codex", "gpt", 1000, 5, 1, 5),
			},
		},
	}}
	hour := func(h string, clients, models []string, in, out int64, cost float64, msgs int) HourlyEntry {
		return HourlyEntry{Hour: "2026-12-13 " + h, Clients: clients, Models: models, Input: in, Output: out, Cost: cost, MessageCount: msgs}
	}
	hourly := &HourlyReport{Entries: []HourlyEntry{
		hour("09:00", []string{"claude"}, []string{"opus"}, 40, 20, 2, 3),
		hour("10:00", []string{"claude"}, []string{"opus", "haiku"}, 40, 14, 1.3, 6),
		hour("14:00", []string{"codex"}, []string{"gpt"}, 1000, 5, 1, 5),
	}}
	msgs := remoteMessages(graph, hourly, now)

	d := BuildDash(msgs, nil, DashQuery{Range: RangeToday, Dim: DimModel, Now: now})
	if d.Total.Tokens != 1119 || d.Total.Requests != 14 || d.Turns != 6 || math.Abs(d.Total.Cost-4.3) > 1e-9 {
		t.Fatalf("today: %+v turns %d", d.Total, d.Turns)
	}
	for _, s := range d.Series { // each model's day is exact
		if want := map[string]int64{"opus": 101, "haiku": 13, "gpt": 1005}[s.Label]; s.Tokens != want {
			t.Errorf("%s: %d tokens, want %d", s.Label, s.Tokens, want)
		}
	}
	for h, want := range map[int]int64{9: 60, 10: 54, 14: 1005} { // and so is each hour
		if got := d.Buckets[h].Total.Tokens; got < want-1 || got > want+1 {
			t.Errorf("%d:00: %d tokens, want %d", h, got, want)
		}
	}
	if !d.Estimated {
		t.Error("two models share 10:00, not marked estimated")
	}
	if d.Live.Last10 != 0 || d.Live.Active != 0 {
		t.Errorf("rollups counted as live: %+v", d.Live)
	}

	d = BuildDash(msgs, nil, DashQuery{Range: Range30d, Dim: DimModel, Now: now})
	if d.Total.Tokens != 1169 || d.Total.Unpriced != 3 || d.Estimated || d.Buckets[28].Total.Tokens != 50 {
		t.Fatalf("30d: %+v estimated %v", d.Total, d.Estimated)
	}
	d = BuildDash(msgs, nil, DashQuery{Range: RangeAll, Dim: DimModel, Now: now})
	if d.Total.Tokens != 1171 || d.Estimated {
		t.Fatalf("all: %+v estimated %v", d.Total, d.Estimated)
	}
}

func TestWholeParts(t *testing.T) {
	for _, tc := range []struct {
		parts []float64
		total int64
	}{{[]float64{0.5, 0.5, 0.5, 0.5}, 2}, {[]float64{0, 1.4, 1.6, 0}, 3}, {[]float64{0, 0}, 0}, {[]float64{1e15, 2e15}, 3e15}} {
		sum := int64(0)
		for _, v := range wholeParts(tc.parts, tc.total) {
			if v < 0 {
				t.Errorf("%v: negative part", tc.parts)
			}
			sum += v
		}
		if sum != tc.total {
			t.Errorf("%v: sum %d, want %d", tc.parts, sum, tc.total)
		}
	}
}

// The payloads are shaped as the engine's own fixtures.
func TestDeviceRead(t *testing.T) {
	now := time.Date(2021, 3, 14, 18, 0, 0, 0, time.UTC)
	graph := func(state, reason string) *remoteGraphPayload {
		p, err := decodeEnvelope[remoteGraphPayload]([]byte(`{"ok":true,"data":{"contributions":[{"date":"2021-03-14","turnsByClient":{},
			"clients":[{"client":"claude","modelId":"m","providerId":"p","messages":1,"cost":0.0,"tokens":{"input":13,"output":2,"cacheRead":0,"cacheWrite":0,"reasoning":0}}]}],
			"devices":[{"id":"0000000000000001","label":null,"lastSuccessAt":1622548800,"costIncomplete":true,"reason":` + reason + `,"state":"` + state + `"}]}}`))
		if err != nil {
			t.Fatal(err)
		}
		return &p
	}
	hourly := func(state string) *remoteHourlyPayload {
		p, err := decodeEnvelope[remoteHourlyPayload]([]byte(`{"ok":true,"data":{"totalCost":0.0,"entries":[{"hour":"2021-03-14 12:00","clients":["claude"],"models":["m"],
			"input":13,"output":2,"total":15,"messageCount":1}],"devices":[{"id":"0000000000000001","lastSuccessAt":1622548800,"reason":null,"state":"` + state + `"}]}}`))
		if err != nil {
			t.Fatal(err)
		}
		return &p
	}

	d := Device{Key: "k", Access: "active"}.read(graph("fresh", "null"), hourly("fresh"), now)
	if d.Problem() != "" || len(d.Messages) != 1 || d.Messages[0].Tokens() != 15 || !d.CostIncomplete || d.At.Unix() != 1622548800 {
		t.Fatalf("fresh: %+v", d)
	}
	if got := time.UnixMilli(d.Messages[0].Timestamp).UTC(); got.Hour() != 12 {
		t.Errorf("at %v", got)
	}
	d = d.read(graph("unavailable", `"unreachable"`), hourly("unavailable"), now)
	if d.Problem() != "連不上" || len(d.Messages) != 1 {
		t.Fatalf("an unreachable device lost its usage: %+v", d)
	}
	// the day came, the hours were refused: the two stay together
	d = d.read(graph("fresh", "null"), hourly("refused"), now)
	if d.Problem() == "" || len(d.Messages) != 1 {
		t.Fatalf("half an answer: %+v", d)
	}

	var peers []RemotePeer
	if err := json.Unmarshal([]byte(`[{"producerStatic":"k","nodeLabel":"de‮sk","host":"127.0.0.1","port":40001,"state":"revoked"},
		{"producerStatic":"n","nodeLabel":null,"host":"::1","port":2,"state":"active"}]`), &peers); err != nil {
		t.Fatal(err)
	}
	devs := mergeDevices([]Device{d}, peers)
	if len(devs) != 2 || devs[0].Name != "desk" || devs[0].Messages != nil || devs[0].Problem() != "已停止分享" || devs[1].Name != "[::1]:2" {
		t.Fatalf("merged: %+v", devs)
	}
}

func TestLocalTimezone(t *testing.T) {
	tz, err := localTimezone()
	if err != nil {
		t.Fatal(err)
	}
	t.Log(tz)
}

// Reading an invitation opens no store and connects to nothing.
func TestRemoteErrors(t *testing.T) {
	if !Available() {
		t.Skip("tb_core_ffi.dll not available")
	}
	_, err := PairDestination("not an invitation")
	if err == nil {
		t.Fatal("accepted")
	}
	t.Log(err) // notRunning: the store was never opened
	if _, err := RemotePeers(); err == nil || err.Error() != "notRunning" {
		t.Fatalf("peers: %v", err)
	}
}
