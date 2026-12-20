// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package containers

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// TestParseLogsQueryCarriesTheWindowAroundALine: since and until reach the query, so a finding can
// open the logs around its own timestamp; a malformed bound is refused.
func TestParseLogsQueryCarriesTheWindowAroundALine(t *testing.T) {
	q, ok := parseLogsQuery(httptest.NewRequest("GET", "/logs?tail=2000&since=2026-12-19T10:00:00Z&until=2026-12-19T10:05:00Z", nil))
	if !ok || q.Since != "2026-12-19T10:00:00Z" || q.Until != "2026-12-19T10:05:00Z" || q.Tail != "2000" {
		t.Fatalf("window = %+v (%v)", q, ok)
	}
	for _, bad := range []string{"until=yesterday", "since=-5", "until=2026-12-19%0d%0a", "tail=0", "tail=5000"} {
		if _, ok := parseLogsQuery(httptest.NewRequest("GET", "/logs?"+bad, nil)); ok {
			t.Errorf("%s was accepted", bad)
		}
	}
	if q, ok := parseLogsQuery(httptest.NewRequest("GET", "/logs", nil)); !ok || q.Tail != "100" || q.Until != "" {
		t.Fatalf("default = %+v (%v)", q, ok)
	}
}

// TestLogsOptionsReachDockerWithTheWindowAndNoTail: until and since reach the SDK options, and a
// window drops the tail (Docker would apply it before the time filter and empty an older window).
func TestLogsOptionsReachDockerWithTheWindowAndNoTail(t *testing.T) {
	w := logsOptions(LogsQuery{Tail: "2000", Since: "2026-12-19T10:00:00Z", Until: "2026-12-19T10:05:00Z"}, true, true)
	if w.Until != "2026-12-19T10:05:00Z" || w.Since != "2026-12-19T10:00:00Z" {
		t.Fatalf("window options = %+v", w)
	}
	if w.Tail != "all" {
		t.Fatalf("a window carries tail %q, want all", w.Tail)
	}
	last := logsOptions(LogsQuery{Tail: "200"}, true, true)
	if last.Tail != "200" || last.Until != "" {
		t.Fatalf("a plain read = %+v", last)
	}
	if got := logsOptions(LogsQuery{Since: "5"}, true, true); got.Tail != "100" {
		t.Fatalf("since alone keeps its tail: %+v", got)
	}
}

// TestWindowLogLinesKeepsTheHitAndInterleavesStreams: stdout then stderr are merged by timestamp,
// and an oversized window keeps the lines around its middle, so the hit is never cut off.
func TestWindowLogLinesKeepsTheHitAndInterleavesStreams(t *testing.T) {
	base := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	line := func(sec int, msg string) string {
		return base.Add(time.Duration(sec)*time.Second).Format(time.RFC3339Nano) + " " + msg + "\n"
	}
	var stdout, stderr strings.Builder
	for i := 0; i < 100; i += 2 {
		stdout.WriteString(line(i, "out"))
	}
	for i := 1; i < 100; i += 2 {
		stderr.WriteString(line(i, "err"))
	}
	stderr.WriteString("") // the hit is a stderr line, last in the concatenated text
	hit := line(70, "HIT")
	since, until := base.Add(20*time.Second).Format(time.RFC3339), base.Add(120*time.Second).Format(time.RFC3339)
	got := windowLogLines(stdout.String()+stderr.String()+hit, since, until, 10)
	lines := strings.Split(strings.TrimSuffix(got, "\n"), "\n")
	if len(lines) != 10 || !strings.Contains(got, "HIT") {
		t.Fatalf("capped window lost the hit or the cap: %d lines\n%s", len(lines), got)
	}
	for i := 1; i < len(lines); i++ {
		if lines[i][:20] < lines[i-1][:20] {
			t.Fatalf("lines are not in time order:\n%s", got)
		}
	}
	if all := windowLogLines(stdout.String()+stderr.String(), since, until, 1000); !strings.HasPrefix(all, line(0, "out")+line(1, "err")) {
		t.Fatalf("stdout and stderr were not interleaved:\n%s", all)
	}
}
