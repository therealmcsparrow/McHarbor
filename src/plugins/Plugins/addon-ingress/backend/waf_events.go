// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/netip"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	// corazaLogger is the zap logger name coraza-caddy logs matched rules under: Caddy names a module's
	// logger after its module id, and the handler's id is http.handlers.waf.
	corazaLogger   = "http.handlers.waf"
	maxEventPath   = 512
	maxEventMsg    = 300
	maxLogLineSize = 64 << 10
	maxWAFLogBytes = 16 << 20
)

var (
	// corazaFieldRe matches one `[name "value"]` field of a Coraza error log, the value Go-quoted.
	corazaFieldRe = regexp.MustCompile(`\[([a-z_]+) ("(?:[^"\\]|\\.)*")\]`)
	// corazaHeadRe is the start of a matched-rule message: an optional client field, then Coraza's verdict.
	// Anchoring it keeps a rule message or URI that merely contains "Access denied" from reading as a block.
	corazaHeadRe = regexp.MustCompile(`^(?:\[client "(?:[^"\\]|\\.)*"\] )?Coraza: (Access denied|Warning)`)
)

// corazaRecord is one matched rule read out of the controller's log.
type corazaRecord struct {
	at       time.Time
	rawTS    string
	ruleID   int
	msg      string
	severity string
	client   string
	uri      string
	uniqueID string
	blocked  bool
}

// ParseWAFLog reads Docker-timestamped controller log lines. It returns the Coraza matched-rule records
// and the timestamp of the last line read, matched or not, which is where the next read resumes.
func ParseWAFLog(lines []string) ([]corazaRecord, string) {
	var out []corazaRecord
	last := ""
	for _, line := range lines {
		ts, rest, ok := strings.Cut(line, " ")
		if !ok {
			continue
		}
		at, err := time.Parse(time.RFC3339Nano, ts)
		if err != nil {
			continue
		}
		last = ts
		if rec, ok := parseCorazaEntry(rest); ok {
			rec.at, rec.rawTS = at, ts
			out = append(out, rec)
		}
	}
	return out, last
}

func parseCorazaEntry(raw string) (corazaRecord, bool) {
	var entry struct {
		Logger string `json:"logger"`
		Msg    string `json:"msg"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(raw)), &entry); err != nil {
		return corazaRecord{}, false
	}
	head := corazaHeadRe.FindStringSubmatch(entry.Msg)
	if entry.Logger != corazaLogger || head == nil {
		return corazaRecord{}, false
	}
	fields := map[string]string{}
	for _, m := range corazaFieldRe.FindAllStringSubmatch(entry.Msg, -1) {
		if _, seen := fields[m[1]]; seen {
			continue
		}
		v, err := strconv.Unquote(m[2])
		if err != nil {
			continue
		}
		fields[m[1]] = v
	}
	id, err := strconv.Atoi(fields["id"])
	if err != nil || id <= 0 {
		return corazaRecord{}, false
	}
	return corazaRecord{
		ruleID: id, msg: fields["msg"], severity: fields["severity"], client: fields["client"],
		uri: fields["uri"], uniqueID: fields["unique_id"], blocked: head[1] == "Access denied",
	}, true
}

// isMarker reports whether a record is one of McHarbor's own per-route marker rules.
func (r corazaRecord) isMarker() bool {
	return r.ruleID >= wafLocalIDBase && r.ruleID <= wafLocalIDMax
}

// assembleWAFEvents turns records into events. A transaction's route comes from the marker rule its
// site logged for it; without one (the marker did not fire, or landed in another read) the route is the
// single firewall route whose prefix is the longest match of the path, else none.
func assembleWAFEvents(envID string, records []corazaRecord, routes []Route) []WAFEvent {
	byID := map[string]Route{}
	for _, r := range routes {
		byID[r.ID] = r
	}
	marked := map[string]string{}
	for _, rec := range records {
		if rec.isMarker() && rec.uniqueID != "" && strings.HasPrefix(rec.msg, wafMarkerPrefix) {
			marked[rec.uniqueID] = strings.TrimPrefix(rec.msg, wafMarkerPrefix)
		}
	}
	out := make([]WAFEvent, 0, len(records))
	for _, rec := range records {
		if rec.isMarker() {
			continue
		}
		path, _, _ := strings.Cut(rec.uri, "?")
		path = truncateRunes(path, maxEventPath)
		route, ok := byID[marked[rec.uniqueID]]
		if !ok || rec.uniqueID == "" {
			route, ok = routeForPath(routes, path)
		}
		ev := WAFEvent{
			EnvironmentID: envID, Path: path, RuleID: rec.ruleID, Message: truncateRunes(rec.msg, maxEventMsg),
			Severity: rec.severity, Action: "detected", ClientNet: truncateClient(rec.client),
			At: rec.at.UTC().Format(wafEventTimeLayout),
		}
		if rec.blocked {
			ev.Action = "blocked"
		}
		if ok {
			ev.RouteID, ev.Host = route.ID, route.Host
		}
		sum := sha256.Sum256([]byte(envID + "|" + rec.rawTS + "|" + strconv.Itoa(rec.ruleID) + "|" + rec.uniqueID + "|" + rec.msg))
		ev.key = hex.EncodeToString(sum[:16])
		out = append(out, ev)
	}
	return out
}

// routeForPath is the firewall route owning path when exactly one does at the longest matching prefix.
func routeForPath(routes []Route, reqPath string) (Route, bool) {
	cleaned := strings.ToLower(path.Clean("/" + reqPath))
	best, bestLen, count := Route{}, -1, 0
	for _, r := range routes {
		if r.WAFMode == WAFOff || r.WAFMode == "" {
			continue
		}
		p := wafPrefix(r)
		if !strings.HasPrefix(cleaned, p) {
			continue
		}
		switch {
		case len(p) > bestLen:
			best, bestLen, count = r, len(p), 1
		case len(p) == bestLen:
			count++
		}
	}
	return best, count == 1
}

// truncateClient keeps only the client's network, /24 for IPv4 and /48 for IPv6, because a full
// address is personal data the firewall view does not need.
func truncateClient(raw string) string {
	a, err := netip.ParseAddr(strings.TrimSpace(raw))
	if err != nil {
		return ""
	}
	a = a.Unmap().WithZone("")
	bits := 48
	if a.Is4() {
		bits = 24
	}
	p, err := a.Prefix(bits)
	if err != nil {
		return ""
	}
	return p.String()
}

func truncateRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

// errLogFrame is returned for a log stream whose multiplexing header is malformed.
var errLogFrame = errors.New("ingress: malformed container log frame")

// demuxLogLines reads Docker's multiplexed log stream (an 8-byte header per frame: stream, three zero
// bytes, a big-endian length) into lines, stopping after maxLines complete lines or maxWAFLogBytes.
func demuxLogLines(r io.Reader, maxLines int) ([]string, error) {
	var (
		lines   []string
		partial strings.Builder
		header  [8]byte
		read    int
	)
	for len(lines) < maxLines && read < maxWAFLogBytes {
		if _, err := io.ReadFull(r, header[:]); err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return lines, err
		}
		if header[0] > 2 || header[1] != 0 || header[2] != 0 || header[3] != 0 {
			return lines, errLogFrame
		}
		size := int(binary.BigEndian.Uint32(header[4:]))
		if size > maxLogLineSize*4 {
			return lines, errLogFrame
		}
		buf := make([]byte, size)
		if _, err := io.ReadFull(r, buf); err != nil {
			return lines, err
		}
		read += size
		for _, b := range buf {
			if b == '\n' {
				lines = append(lines, partial.String())
				partial.Reset()
				continue
			}
			if partial.Len() < maxLogLineSize {
				partial.WriteByte(b)
			}
		}
	}
	return lines, nil
}
