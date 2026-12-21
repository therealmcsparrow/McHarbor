// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// The bounds a query is held to here as well as on the host, so a direct call to the plugin
// route cannot ask for more than the Logs page can.
const (
	maxQueryLimit  = 1000
	maxQueryRange  = 30 * 24 * time.Hour
	maxQueryText   = 1024
	maxQueryRegex  = 256
	maxLabelValue  = 256
	queryTimeout   = 15 * time.Second
	defaultLimit   = 500
	maxCursorChars = 20
)

// filterKeys are the stream labels a user may filter on; anything else is refused, so the
// environment label in particular can never be set from a request.
var filterKeys = []string{"stack", "service", "container", "namespace", "pod"}

// queryRequest is the search the host sends. The environment comes from ?env=, never from here.
type queryRequest struct {
	Start  time.Time         `json:"start"`
	End    time.Time         `json:"end"`
	Labels map[string]string `json:"labels"`
	Text   string            `json:"text"`
	Mode   string            `json:"mode"`
	Limit  int               `json:"limit"`
	Cursor string            `json:"cursor"`
	// Since is a duration such as 1h that stands for the range ending now, for a caller (the CLI)
	// that has no clock of its own; an explicit Start or End wins over it.
	Since string `json:"since"`
}

// applySince turns Since into a range ending at now. It does nothing when Since is empty, so a
// caller that sends both ends is read exactly as before.
func (q *queryRequest) applySince(now time.Time) error {
	if q.Since == "" {
		return nil
	}
	d, err := time.ParseDuration(q.Since)
	if err != nil || d <= 0 || d > maxQueryRange {
		return fmt.Errorf("%w: since", ErrInvalidInput)
	}
	if q.End.IsZero() {
		q.End = now.UTC()
	}
	if q.Start.IsZero() {
		q.Start = q.End.Add(-d)
	}
	return nil
}

// validateQuery bounds the request and fills defaults. It never trusts the host to have done it.
func validateQuery(q *queryRequest) error {
	if q.Limit == 0 {
		q.Limit = defaultLimit
	}
	if q.Limit < 1 || q.Limit > maxQueryLimit {
		return fmt.Errorf("%w: limit %d", ErrInvalidInput, q.Limit)
	}
	if q.Start.IsZero() || q.End.IsZero() || !q.End.After(q.Start) || q.End.Sub(q.Start) > maxQueryRange {
		return fmt.Errorf("%w: time range", ErrInvalidInput)
	}
	if q.Mode == "" {
		q.Mode = "contains"
	}
	if q.Cursor != "" {
		ns, err := strconv.ParseInt(q.Cursor, 10, 64)
		if err != nil || len(q.Cursor) > maxCursorChars || ns <= q.Start.UnixNano() || ns > q.End.UnixNano() {
			return fmt.Errorf("%w: cursor", ErrInvalidInput)
		}
	}
	return nil
}

// labelValue refuses a value that is not printable UTF-8 or is too long. Quoting would keep any
// value inside its matcher; refusing control characters keeps the query readable in the audit.
func labelValue(v string) error {
	if len(v) > maxLabelValue || !utf8.ValidString(v) {
		return fmt.Errorf("%w: label value", ErrInvalidInput)
	}
	for _, r := range v {
		if unicode.IsControl(r) {
			return fmt.Errorf("%w: label value", ErrInvalidInput)
		}
	}
	return nil
}

// buildLogQL turns structured input into a LogQL log query. The stream selector always starts
// with the environment's own label; user labels are allow-listed keys with values quoted by
// strconv.Quote, which LogQL's lexer reads back with Go's unquoting, so no value can close its
// matcher. Text becomes a case-insensitive line filter; raw LogQL is never accepted.
func buildLogQL(envID string, labels map[string]string, text, mode string) (string, error) {
	if !validEnvID(envID) {
		return "", fmt.Errorf("%w: environment", ErrInvalidInput)
	}
	keys := make([]string, 0, len(labels))
	for k, v := range labels {
		if !slices.Contains(filterKeys, k) {
			return "", fmt.Errorf("%w: label %q", ErrInvalidInput, k)
		}
		if err := labelValue(v); err != nil {
			return "", err
		}
		if v != "" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteString("{" + envLabel + "=" + strconv.Quote(envID))
	for _, k := range keys {
		b.WriteString(", " + k + "=" + strconv.Quote(labels[k]))
	}
	b.WriteString("}")
	filter, err := lineFilter(text, mode)
	if err != nil {
		return "", err
	}
	if filter != "" {
		b.WriteString(" |~ " + strconv.Quote(filter))
	}
	return b.String(), nil
}

// lineFilter is the RE2 pattern for the filter bar's three modes, all case-insensitive like the
// live view: contains is a quoted substring, exact the whole trimmed line, regex the user's own.
func lineFilter(text, mode string) (string, error) {
	text = strings.TrimSpace(text)
	if len(text) > maxQueryText || !utf8.ValidString(text) || strings.ContainsAny(text, "\r\n\x00") {
		return "", fmt.Errorf("%w: text", ErrInvalidInput)
	}
	if text == "" {
		return "", nil
	}
	switch mode {
	case "contains":
		return "(?i)" + regexp.QuoteMeta(text), nil
	case "exact":
		return `(?i)^\s*` + regexp.QuoteMeta(text) + `\s*$`, nil
	case "regex":
		if len(text) > maxQueryRegex {
			return "", fmt.Errorf("%w: regex length", ErrInvalidInput)
		}
		if _, err := regexp.Compile(text); err != nil {
			return "", fmt.Errorf("%w: regex: %w", ErrInvalidInput, err)
		}
		return "(?i)" + text, nil
	default:
		return "", fmt.Errorf("%w: mode %q", ErrInvalidInput, mode)
	}
}
