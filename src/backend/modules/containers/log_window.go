// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package containers

import (
	"sort"
	"strconv"
	"strings"
	"time"
)

// logLineTime reads the RFC 3339 stamp a timestamped log line starts with.
func logLineTime(line string) (time.Time, bool) {
	stamp, _, ok := strings.Cut(line, " ")
	if !ok {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339Nano, stamp)
	return t, err == nil
}

// logBound reads a since or until value: an RFC 3339 time or Unix seconds.
func logBound(v string) (time.Time, bool) {
	if t, err := time.Parse(time.RFC3339Nano, v); err == nil {
		return t, true
	}
	if f, err := strconv.ParseFloat(v, 64); err == nil {
		return time.Unix(0, int64(f*1e9)), true
	}
	return time.Time{}, false
}

// windowLogLines orders a window's lines by timestamp, so stdout and stderr interleave as they were
// written, and keeps at most limit of them: those nearest the window's middle, which is the time a
// finding link centred it on. An unstamped line follows the line before it.
func windowLogLines(text, since, until string, limit int) string {
	text = strings.TrimSuffix(text, "\n")
	if text == "" {
		return ""
	}
	type entry struct {
		at   time.Time
		line string
	}
	var entries []entry
	var last time.Time
	for _, line := range strings.Split(text, "\n") {
		if t, ok := logLineTime(line); ok {
			last = t
		}
		entries = append(entries, entry{at: last, line: line})
	}
	sort.SliceStable(entries, func(a, b int) bool { return entries[a].at.Before(entries[b].at) })
	from, to := 0, len(entries)
	if len(entries) > limit {
		lo, okLo := logBound(since)
		hi, okHi := logBound(until)
		mid := hi
		if okLo && okHi {
			mid = lo.Add(hi.Sub(lo) / 2)
		}
		nearest, gap := 0, time.Duration(1<<62)
		for i, e := range entries {
			d := e.at.Sub(mid)
			if d < 0 {
				d = -d
			}
			if d < gap {
				nearest, gap = i, d
			}
		}
		from = nearest - limit/2
		if from < 0 {
			from = 0
		}
		to = from + limit
		if to > len(entries) {
			to = len(entries)
			from = to - limit
		}
	}
	var out strings.Builder
	for _, e := range entries[from:to] {
		out.WriteString(e.line)
		out.WriteByte('\n')
	}
	return out.String()
}
