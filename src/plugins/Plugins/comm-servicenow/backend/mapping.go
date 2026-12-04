// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"strings"

	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/incident"
)

const (
	correlationMax = 100
	eventKeyMax    = 255
	maxSummary     = 160
)

var (
	safeKey = regexp.MustCompile(`^[A-Za-z0-9:_.-]+$`)
	safeID  = regexp.MustCompile(`^[A-Za-z0-9]{1,64}$`)
)

// correlationKey returns the dedup key verbatim when it is short and made only of characters that
// are inert in an encoded query, and a hash otherwise. ^ joins clauses and a javascript: value is
// evaluated by the instance, so an alert-derived string must never reach a query unhashed.
func correlationKey(dedupKey string, max int) string {
	lower := strings.ToLower(dedupKey)
	if len(dedupKey) <= max && safeKey.MatchString(dedupKey) && !strings.Contains(lower, "javascript") && !strings.HasPrefix(lower, "gs.") {
		return dedupKey
	}
	sum := sha256.Sum256([]byte(dedupKey))
	return "mchk" + hex.EncodeToString(sum[:])
}

// describe builds the plain-text description or work note; ServiceNow renders it escaped.
func describe(ev incident.Event) string {
	var b strings.Builder
	b.WriteString(ev.Message)
	fmt.Fprintf(&b, "\n\nEnvironment: %s\nSubject: %s\nAlert: %s\nMcHarbor key: %s", ev.EnvironmentName, ev.SubjectName, ev.AlertName, ev.DedupKey)
	if ev.Link != "" {
		b.WriteString("\nOpen in McHarbor: " + ev.Link)
	}
	return b.String()
}

func setIf(m map[string]string, k, v string) {
	if v != "" {
		m[k] = v
	}
}

func truncate(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

// mapState maps an incident state choice to the host's vocabulary; a custom state is open
// because nothing says a human has taken the incident.
func mapState(s string) incident.RemoteState {
	switch strings.TrimSpace(s) {
	case "2", "3":
		return incident.RemoteAcknowledged
	case "6":
		return incident.RemoteResolved
	case "7":
		return incident.RemoteClosed
	case "8":
		return incident.RemoteCancelled
	default:
		return incident.RemoteOpen
	}
}

// mapAlertState maps an em_alert row: Closed is closed, and an open alert is acknowledged once an
// operator has acknowledged it.
func mapAlertState(state, acknowledged string) incident.RemoteState {
	if strings.EqualFold(strings.TrimSpace(state), "Closed") {
		return incident.RemoteClosed
	}
	if strings.EqualFold(strings.TrimSpace(acknowledged), "true") {
		return incident.RemoteAcknowledged
	}
	return incident.RemoteOpen
}
