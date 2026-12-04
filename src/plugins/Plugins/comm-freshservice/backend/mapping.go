// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"html"
	"net/url"
	"strings"

	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/incident"
)

const maxSubjectRunes = 250

// token is the correlation value stored in the tag or custom field; it is [a-z0-9] only, so no
// alert text ever reaches the filter query.
func token(dedupKey string) string {
	sum := sha256.Sum256([]byte(dedupKey))
	return "mchk" + hex.EncodeToString(sum[:])[:16]
}

// render builds the HTML body; every alert string is escaped and the only markup is the plugin's
// own, with a link emitted only when it parses as https.
func render(ev incident.Event) string {
	var b strings.Builder
	b.WriteString("<p>" + strings.ReplaceAll(html.EscapeString(ev.Message), "\n", "<br>") + "</p>")
	b.WriteString("<p>Environment: " + html.EscapeString(ev.EnvironmentName) + "<br>Subject: " + html.EscapeString(ev.SubjectName) +
		"<br>Alert: " + html.EscapeString(ev.AlertName) + "<br>McHarbor key: " + html.EscapeString(ev.DedupKey) + "</p>")
	if u, err := url.Parse(ev.Link); err == nil && u.Scheme == "https" && u.Host != "" {
		b.WriteString(`<p><a href="` + html.EscapeString(u.String()) + `">Open in McHarbor</a></p>`)
	}
	return b.String()
}

func truncate(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// mapStatus maps a Freshservice status id to the host's state; an unknown custom status is
// acknowledged because an agent-set status means a human touched the ticket.
func mapStatus(cfg fsConfig, id int) incident.RemoteState {
	switch {
	case id == 2:
		return incident.RemoteOpen
	case id == 3:
		return incident.RemoteAcknowledged
	case id == 4:
		return incident.RemoteResolved
	case id == 5:
		return incident.RemoteClosed
	case cfg.CancelStatus[id]:
		return incident.RemoteCancelled
	default:
		return incident.RemoteAcknowledged
	}
}

func mapStatusName(name string) (int, bool) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "open":
		return 2, true
	case "pending":
		return 3, true
	case "resolved":
		return 4, true
	case "closed":
		return 5, true
	}
	return 0, false
}
