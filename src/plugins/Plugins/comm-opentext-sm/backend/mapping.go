// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"html"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/incident"
)

const maxLabelRunes = 250

func hashKey(key string, n int) string {
	sum := sha256.Sum256([]byte(key))
	h := hex.EncodeToString(sum[:])
	if n > 0 && n < len(h) {
		return h[:n]
	}
	return h
}

// externalID is the correlation value written to ext_properties.ExternalId; it is hex only, so no
// alert text ever reaches a vendor record as an identifier.
func externalID(dedupKey string) string { return "mch-" + hashKey(dedupKey, 40) }

// mapRemote maps OpenText's Status and PhaseId to the host's state. Rejected wins, then the
// phase, then Complete; the Status prefixes are stripped because 24.x and 25.x differ.
func mapRemote(status, phase string) incident.RemoteState {
	s := strings.TrimPrefix(strings.TrimPrefix(status, "RequestStatus"), "IncidentStatus")
	switch {
	case s == "Rejected":
		return incident.RemoteCancelled
	case phase == "Close":
		return incident.RemoteClosed
	case phase == "Review", s == "Complete":
		return incident.RemoteResolved
	case phase == "FirstLineSupport", phase == "Escalate", s == "InProgress", s == "Pending", s == "Suspended", s == "PendingVendor", s == "PendingExternalServiceDesk":
		return incident.RemoteAcknowledged
	default:
		return incident.RemoteOpen
	}
}

// truncate is rune-safe and flattens whitespace so a title stays one line.
func truncate(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// htmlBody builds the rich-text Description; every alert value is escaped and the only markup is
// the plugin's own, with a link emitted only when it parses as https.
func htmlBody(ev incident.Event) string {
	var b strings.Builder
	b.WriteString("<p>" + strings.ReplaceAll(html.EscapeString(ev.Message), "\n", "<br>") + "</p>")
	b.WriteString("<p>Environment: " + html.EscapeString(ev.EnvironmentName) + "<br>Subject: " + html.EscapeString(ev.SubjectName) +
		"<br>Alert: " + html.EscapeString(ev.AlertName) + "<br>McHarbor key: " + html.EscapeString(ev.DedupKey) + "</p>")
	if u, err := url.Parse(ev.Link); err == nil && u.Scheme == "https" && u.Host != "" {
		b.WriteString(`<p><a href="` + html.EscapeString(u.String()) + `">Open in McHarbor</a></p>`)
	}
	return b.String()
}

// commentBody is the comment text; comment bodies are rich text too, so it is escaped as well.
func commentBody(ev incident.Event) string {
	return "<p>" + strings.ReplaceAll(html.EscapeString(string(ev.State)+": "+ev.Message), "\n", "<br>") + "</p>"
}

// str reads a property as text; CES returns timestamps as JSON numbers, which fmt.Sprint would
// print in e+12 form, so floats are formatted without an exponent.
func str(m map[string]any, k string) string {
	switch v := m[k].(type) {
	case nil:
		return ""
	case string:
		return v
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	default:
		return strings.TrimSpace(strings.Trim(strings.TrimSpace(jsonText(v)), `"`))
	}
}

func jsonText(v any) string { return strings.TrimSpace(fmt.Sprint(v)) }

func millis(raw string, fallback time.Time) time.Time {
	raw = strings.TrimSpace(raw)
	if ms, err := strconv.ParseInt(raw, 10, 64); err == nil && ms > 0 {
		return time.UnixMilli(ms)
	}
	if f, err := strconv.ParseFloat(raw, 64); err == nil && f > 0 {
		return time.UnixMilli(int64(f))
	}
	return fallback
}
