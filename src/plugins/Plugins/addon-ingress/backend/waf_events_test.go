// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

func fixtureLines(t *testing.T) []string {
	t.Helper()
	raw, err := os.ReadFile("testdata/waf/coraza-audit.txt")
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimRight(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n"), "\n")
}

func TestCorazaLogFixtureParsesIntoEvents(t *testing.T) {
	records, last := ParseWAFLog(fixtureLines(t))
	if last != "2026-12-19T10:00:04.000000000Z" {
		t.Fatalf("cursor %q must be the last timestamped line, matched or not", last)
	}
	if len(records) != 4 {
		t.Fatalf("records = %d, want 4 (three rule matches and one marker)", len(records))
	}
	routes := wafRoutes(WAFDetect, WAFBlock, WAFOff)
	events := assembleWAFEvents("e1", records, routes)
	if len(events) != 3 {
		t.Fatalf("events = %+v, want three (the marker is not an event)", events)
	}
	sqli, block, rce := events[0], events[1], events[2]
	if sqli.RuleID != 942100 || sqli.Action != "detected" || sqli.Severity != "critical" ||
		sqli.Message != "SQL Injection Attack Detected via libinjection" {
		t.Fatalf("sqli = %+v", sqli)
	}
	if sqli.RouteID != "r2api" || sqli.Host != "app.example.com" || block.RouteID != "r2api" {
		t.Fatalf("the marker did not name the route: %+v %+v", sqli, block)
	}
	if sqli.Path != "/api/search" || strings.Contains(sqli.Path, "?") {
		t.Fatalf("path %q must lose its query string", sqli.Path)
	}
	if sqli.ClientNet != "203.0.113.0/24" || strings.Contains(sqli.ClientNet, "77") {
		t.Fatalf("client %q must be cut to its /24", sqli.ClientNet)
	}
	if block.RuleID != 949110 || block.Action != "blocked" {
		t.Fatalf("block = %+v", block)
	}
	if rce.ClientNet != "2001:db8:abcd::/48" {
		t.Fatalf("IPv6 client %q must be cut to its /48", rce.ClientNet)
	}
	if rce.RouteID != "r1app" || rce.Host != "app.example.com" {
		t.Fatalf("an unmarked event falls back to the one firewall route owning its path: %+v", rce)
	}
	if rce.At != "2026-12-19T10:00:02.000000000Z" {
		t.Fatalf("at %q", rce.At)
	}
	if sqli.key == "" || sqli.key == block.key {
		t.Fatal("each event needs its own dedupe key")
	}
}

func TestBlockedOnlyFromCorazasOwnVerdict(t *testing.T) {
	ts := "2026-12-19T10:00:00.000000000Z "
	lines := []string{
		ts + `{"logger":"http.handlers.waf","msg":"[client \"10.0.0.1\"] Coraza: Warning. Access denied in a rule message [id \"942100\"] [msg \"Access denied\"] [uri \"/Coraza: Access denied\"] [unique_id \"a\"]"}`,
		ts + `{"logger":"http.handlers.waf","msg":"[client \"10.0.0.1\"] Coraza: Access denied (phase 2). Inbound Anomaly Score Exceeded [id \"949110\"] [unique_id \"b\"]"}`,
		ts + `{"logger":"http.handlers.waf","msg":"Coraza: Access denied (phase 1). [id \"920100\"] [unique_id \"c\"]"}`,
		ts + `{"logger":"http.handlers.waf","msg":"something else mentioning Coraza: Access denied [id \"1\"]"}`,
	}
	records, _ := ParseWAFLog(lines)
	if len(records) != 3 {
		t.Fatalf("records = %+v, want three (a line not starting with Coraza's verdict is not a match)", records)
	}
	if records[0].blocked || !records[1].blocked || !records[2].blocked {
		t.Fatalf("blocked = %v %v %v, want false true true", records[0].blocked, records[1].blocked, records[2].blocked)
	}
}

func TestTruncateClient(t *testing.T) {
	for in, want := range map[string]string{
		"10.1.2.3": "10.1.2.0/24", "::ffff:10.1.2.3": "10.1.2.0/24", "2001:db8:1:2:3::9": "2001:db8:1::/48",
		"fe80::1%eth0": "fe80::/48", "": "", "not-an-ip": "",
	} {
		if got := truncateClient(in); got != want {
			t.Errorf("truncateClient(%q) = %q, want %q", in, got, want)
		}
	}
}

func frame(stream byte, payload string) []byte {
	var h [8]byte
	h[0] = stream
	binary.BigEndian.PutUint32(h[4:], uint32(len(payload)))
	return append(h[:], payload...)
}

func TestDemuxLogLines(t *testing.T) {
	var buf bytes.Buffer
	buf.Write(frame(2, "line one\nline t"))
	buf.Write(frame(1, "wo\nline three\n"))
	buf.Write(frame(2, "line four\npartial"))
	got, err := demuxLogLines(bytes.NewReader(buf.Bytes()), 10)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(got, "|") != "line one|line two|line three|line four" {
		t.Fatalf("lines = %q (a partial last line waits for the next read)", got)
	}
	limited, err := demuxLogLines(bytes.NewReader(buf.Bytes()), 1)
	if err != nil || len(limited) == 0 || len(limited) > 2 || limited[0] != "line one" {
		t.Fatalf("maxLines: %q %v", limited, err)
	}
	if _, err := demuxLogLines(bytes.NewReader([]byte{9, 0, 0, 0, 0, 0, 0, 1, 'x'}), 10); err == nil {
		t.Fatal("a malformed frame header must be an error")
	}
}

// logEngine serves the fixture as the controller's log.
type logEngine struct {
	*upgradeEngine
	lines  []string
	sinces []string
}

func (e *logEngine) ControllerLogs(_ context.Context, _, since string, maxLines int) ([]string, error) {
	e.sinces = append(e.sinces, since)
	if len(e.lines) > maxLines {
		return e.lines[:maxLines], nil
	}
	return e.lines, nil
}

func (g *rig) eventCount(t *testing.T) int {
	t.Helper()
	events, err := g.h.svc.st.wafEvents(context.Background(), "e1", "", "", 1000)
	if err != nil {
		t.Fatal(err)
	}
	return len(events)
}

func TestPollStoresEventsOnceAdvancesTheCursorAndHoldsTheLease(t *testing.T) {
	g, eng, _, id := wafRig(t)
	if code, _, raw := g.call("PUT", "/routes/"+id+"/waf?env=e1", map[string]any{"mode": "detect", "confirm": true}, true); code != http.StatusOK {
		t.Fatalf("enable: %d %s", code, raw)
	}
	le := &logEngine{upgradeEngine: eng, lines: fixtureLines(t)}
	g.h.svc.eng = le
	ctx, at := context.Background(), time.Date(2026, 12, 19, 10, 5, 0, 0, time.UTC)

	n, err := g.h.svc.PollWAF(ctx, "e1", "node-a", at)
	if err != nil || n != 3 || g.eventCount(t) != 3 {
		t.Fatalf("first poll: n=%d err=%v stored=%d", n, err, g.eventCount(t))
	}
	if !strings.HasPrefix(le.sinces[0], "2026-12-19T09:55:00") {
		t.Fatalf("a first read looks back ten minutes, got since %q", le.sinces[0])
	}
	if _, err := g.h.svc.PollWAF(ctx, "e1", "node-a", at.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if g.eventCount(t) != 3 {
		t.Fatalf("re-reading the same lines stored duplicates: %d", g.eventCount(t))
	}
	if le.sinces[1] != "2026-12-19T10:00:04.000000000Z" {
		t.Fatalf("second read since %q, want the last line's timestamp", le.sinces[1])
	}
	if n, err := g.h.svc.PollWAF(ctx, "e1", "node-b", at.Add(2*time.Minute)); err != nil || n != 0 || len(le.sinces) != 2 {
		t.Fatalf("another node read while the lease was held: n=%d err=%v reads=%d", n, err, len(le.sinces))
	}
	if _, err := g.h.svc.PollWAF(ctx, "e1", "node-b", at.Add(wafLeaseTTL+2*time.Minute)); err != nil || len(le.sinces) != 3 {
		t.Fatalf("an expired lease was not taken over: err=%v reads=%d", err, len(le.sinces))
	}

	_, out, raw := g.call("GET", "/waf/events?env=e1&route=r-none", nil, true)
	if len(out["data"].([]any)) != 0 {
		t.Fatalf("route filter: %s", raw)
	}
	_, out, raw = g.call("GET", "/waf/events?env=e1&since=2026-12-19T10:00:02Z", nil, true)
	if len(out["data"].([]any)) != 1 || strings.Contains(raw, "203.0.113.77") {
		t.Fatalf("since filter or raw IP leak: %s", raw)
	}
}

func TestPollSkipsAStockController(t *testing.T) {
	g, eng, _, _ := wafRig(t)
	le := &logEngine{upgradeEngine: eng, lines: fixtureLines(t)}
	g.h.svc.eng = le
	if n, err := g.h.svc.PollWAF(context.Background(), "e1", "node-a", time.Now()); err != nil || n != 0 || len(le.sinces) != 0 {
		t.Fatalf("a stock controller was read: %d %v %v", n, err, le.sinces)
	}
}

func TestRetentionTrimsByAgeAndByCount(t *testing.T) {
	g, _, _, _ := wafRig(t)
	ctx, st := context.Background(), g.h.svc.st
	base := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 12; i++ {
		ev := WAFEvent{EnvironmentID: "e1", RuleID: 942100, Action: "detected", At: base.Add(time.Duration(i) * 24 * time.Hour).Format(wafEventTimeLayout), key: fmt.Sprint(i)}
		if err := st.insertWAFEvent(ctx, ev); err != nil {
			t.Fatal(err)
		}
	}
	other := WAFEvent{EnvironmentID: "e2", RuleID: 1, Action: "detected", At: base.Format(wafEventTimeLayout), key: "x"}
	if err := st.insertWAFEvent(ctx, other); err != nil {
		t.Fatal(err)
	}
	if err := st.trimWAFEvents(ctx, "e1", base.Add(2*24*time.Hour).Format(wafEventTimeLayout), 5); err != nil {
		t.Fatal(err)
	}
	left, err := st.wafEvents(ctx, "e1", "", "", 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(left) != 5 || left[0].At != base.Add(11*24*time.Hour).Format(wafEventTimeLayout) || left[4].At != base.Add(7*24*time.Hour).Format(wafEventTimeLayout) {
		t.Fatalf("kept %d, newest first: %+v", len(left), left)
	}
	if rest, _ := st.wafEvents(ctx, "e2", "", "", 100); len(rest) != 1 {
		t.Fatal("trimming one environment touched another")
	}
}
