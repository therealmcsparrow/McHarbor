// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"errors"
	"math/rand"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// parseSelector reads a stream selector back the way LogQL's lexer does: name, '=', and a Go
// double-quoted string, comma separated, inside braces. It returns the matchers and the rest.
func parseSelector(t *testing.T, q string) (map[string]string, []string, string) {
	t.Helper()
	if !strings.HasPrefix(q, "{") {
		t.Fatalf("query %q does not start with a selector", q)
	}
	rest := q[1:]
	got := map[string]string{}
	var order []string
	for {
		eq := strings.Index(rest, "=")
		if eq <= 0 {
			t.Fatalf("no matcher in %q", rest)
		}
		name := strings.TrimSpace(rest[:eq])
		rest = rest[eq+1:]
		quoted, err := strconv.QuotedPrefix(rest)
		if err != nil {
			t.Fatalf("value of %s is not one quoted string in %q: %v", name, q, err)
		}
		value, err := strconv.Unquote(quoted)
		if err != nil {
			t.Fatal(err)
		}
		if _, dup := got[name]; dup {
			t.Fatalf("matcher %s appears twice in %q", name, q)
		}
		got[name] = value
		order = append(order, name)
		rest = rest[len(quoted):]
		switch {
		case strings.HasPrefix(rest, ", "):
			rest = rest[2:]
		case strings.HasPrefix(rest, "}"):
			return got, order, rest[1:]
		default:
			t.Fatalf("selector continues with %q in %q", rest, q)
		}
	}
}

// randomValue mixes the characters that would end a matcher or start a new one if spliced.
func randomValue(r *rand.Rand) string {
	alphabet := []string{"a", "Z", "9", "\"", "\\", "}", "{", ",", "=", "~", "|", " ", "`", "'", "é", " ", "日", "mcharbor_environment"}
	n := r.Intn(12)
	var b strings.Builder
	for i := 0; i < n; i++ {
		b.WriteString(alphabet[r.Intn(len(alphabet))])
	}
	return b.String()
}

// TestBuildLogQLNoInputEscapesItsMatcher is the property test: whatever label values and text
// a request carries, the query parses back to exactly the environment matcher first, the
// requested matchers with their exact values, and at most one quoted line filter.
func TestBuildLogQLNoInputEscapesItsMatcher(t *testing.T) {
	r := rand.New(rand.NewSource(20261218))
	for i := 0; i < 5000; i++ {
		labels := map[string]string{}
		for _, k := range filterKeys {
			if r.Intn(2) == 0 {
				labels[k] = randomValue(r)
			}
		}
		text := randomValue(r)
		mode := []string{"contains", "exact", "regex"}[r.Intn(3)]
		q, err := buildLogQL("env1", labels, text, mode)
		if err != nil {
			if mode == "regex" && errors.Is(err, ErrInvalidInput) {
				continue
			}
			t.Fatalf("labels %q text %q: %v", labels, text, err)
		}
		got, order, rest := parseSelector(t, q)
		if order[0] != envLabel || got[envLabel] != "env1" {
			t.Fatalf("the environment matcher is not first and intact in %q", q)
		}
		for k, v := range labels {
			if v == "" {
				continue
			}
			if got[k] != v {
				t.Fatalf("label %s: want %q, the query says %q (%s)", k, v, got[k], q)
			}
		}
		if len(got) != 1+countNonEmpty(labels) {
			t.Fatalf("unexpected matchers in %q", q)
		}
		if rest == "" {
			continue
		}
		filter, ok := strings.CutPrefix(rest, " |~ ")
		if !ok {
			t.Fatalf("after the selector: %q", rest)
		}
		quoted, err := strconv.QuotedPrefix(filter)
		if err != nil || quoted != filter {
			t.Fatalf("the line filter is not one quoted string: %q", filter)
		}
		pattern, err := strconv.Unquote(quoted)
		if err != nil {
			t.Fatal(err)
		}
		re := regexp.MustCompile(pattern)
		if mode == "contains" && utf8.ValidString(text) && !re.MatchString("xx"+strings.TrimSpace(text)+"yy") {
			t.Fatalf("contains filter %q does not match its own text %q", pattern, text)
		}
	}
}

func countNonEmpty(m map[string]string) int {
	n := 0
	for _, v := range m {
		if v != "" {
			n++
		}
	}
	return n
}

// TestBuildLogQLRefusesForeignKeys: the environment label and unknown keys cannot be set.
func TestBuildLogQLRefusesForeignKeys(t *testing.T) {
	for _, k := range []string{envLabel, "job", "__name__", "Container"} {
		if _, err := buildLogQL("env1", map[string]string{k: "x"}, "", "contains"); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("label %q: want refused, got %v", k, err)
		}
	}
	for _, v := range []string{"a\nb", "a\x00", strings.Repeat("a", maxLabelValue+1), string([]byte{0xff})} {
		if _, err := buildLogQL("env1", map[string]string{"container": v}, "", "contains"); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("value %q: want refused, got %v", v, err)
		}
	}
	if _, err := buildLogQL(`env"}`, nil, "", "contains"); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("a malformed environment must be refused, got %v", err)
	}
}

// TestLineFilterModes holds the three modes to the live view's meaning.
func TestLineFilterModes(t *testing.T) {
	cases := []struct {
		mode, text, line string
		match            bool
	}{
		{"contains", "Error", "an error here", true},
		{"contains", "a.b", "axb", false},
		{"exact", "Done", "  done ", true},
		{"exact", "Done", "done now", false},
		{"regex", "fail(ed)?", "FAILED", true},
	}
	for _, c := range cases {
		p, err := lineFilter(c.text, c.mode)
		if err != nil {
			t.Fatal(err)
		}
		if got := regexp.MustCompile(p).MatchString(c.line); got != c.match {
			t.Errorf("%s %q on %q: got %v", c.mode, c.text, c.line, got)
		}
	}
	if _, err := lineFilter(strings.Repeat("a", maxQueryRegex+1), "regex"); !errors.Is(err, ErrInvalidInput) {
		t.Error("a regex over the cap must be refused")
	}
	if _, err := lineFilter("(", "regex"); !errors.Is(err, ErrInvalidInput) {
		t.Error("an invalid regex must be refused")
	}
}

// TestValidateQueryBounds holds the plugin's own limits, independent of the host's.
func TestValidateQueryBounds(t *testing.T) {
	end := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	ok := queryRequest{Start: end.Add(-time.Hour), End: end}
	if err := validateQuery(&ok); err != nil || ok.Limit != defaultLimit {
		t.Fatalf("default query: %v limit %d", err, ok.Limit)
	}
	for name, q := range map[string]queryRequest{
		"31 days":       {Start: end.Add(-31 * 24 * time.Hour), End: end},
		"limit 1001":    {Start: end.Add(-time.Hour), End: end, Limit: 1001},
		"inverted":      {Start: end, End: end.Add(-time.Hour)},
		"cursor before": {Start: end.Add(-time.Hour), End: end, Cursor: strconv.FormatInt(end.Add(-2*time.Hour).UnixNano(), 10)},
		"cursor text":   {Start: end.Add(-time.Hour), End: end, Cursor: "abc"},
	} {
		if err := validateQuery(&q); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("%s: want refused, got %v", name, err)
		}
	}
}

// TestApplySinceBuildsTheRangeEndingNow: the CLI sends a duration, and an explicit end or start
// the caller also sent is never overwritten.
func TestApplySinceBuildsTheRangeEndingNow(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	q := queryRequest{Since: "30m"}
	if err := q.applySince(now); err != nil {
		t.Fatal(err)
	}
	if !q.End.Equal(now) || !q.Start.Equal(now.Add(-30*time.Minute)) {
		t.Fatalf("range %s to %s", q.Start, q.End)
	}
	if err := validateQuery(&q); err != nil {
		t.Fatalf("a since range must validate: %v", err)
	}

	start := now.Add(-3 * time.Hour)
	q = queryRequest{Since: "1h", Start: start}
	if err := q.applySince(now); err != nil || !q.Start.Equal(start) || !q.End.Equal(now) {
		t.Fatalf("explicit start lost: %s to %s (%v)", q.Start, q.End, err)
	}

	q = queryRequest{Start: start, End: start.Add(time.Hour)}
	if err := q.applySince(now); err != nil || !q.End.Equal(start.Add(time.Hour)) {
		t.Fatalf("no since must change nothing: %v", err)
	}
}

// TestApplySinceRefusesWhatCannotBeARange: a bad, negative or over-long duration is a bad input,
// and an unset Since leaves a zero range for validateQuery to refuse as before.
func TestApplySinceRefusesWhatCannotBeARange(t *testing.T) {
	now := time.Now()
	for _, since := range []string{"soon", "-1h", "0s", "721h"} {
		q := queryRequest{Since: since}
		if err := q.applySince(now); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("since %q: %v", since, err)
		}
	}
	q := queryRequest{}
	if err := q.applySince(now); err != nil || validateQuery(&q) == nil {
		t.Fatal("an empty query must still fail the range check")
	}
}
