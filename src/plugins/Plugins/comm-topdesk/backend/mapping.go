// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"html"
	"strings"

	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/incident"
)

const (
	externalPrefix    = "mch-"
	externalNumberMax = 60
	briefMax          = 80
)

type tdName struct {
	ID   string `json:"id,omitempty"`
	Name string `json:"name,omitempty"`
}

type tdOperator struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
}

type tdIncident struct {
	ID               string      `json:"id"`
	Number           string      `json:"number"`
	ExternalNumber   string      `json:"externalNumber"`
	Closed           bool        `json:"closed"`
	Completed        bool        `json:"completed"`
	ClosedDate       string      `json:"closedDate"`
	ModificationDate string      `json:"modificationDate"`
	ProcessingStatus *tdName     `json:"processingStatus"`
	Operator         *tdOperator `json:"operator"`
	ArchivingReason  *tdName     `json:"archivingReason"`
}

const incidentFields = "id,number,externalNumber,closed,completed,closedDate,modificationDate,processingStatus,operator,archivingReason"

// ExternalNumber hashes every dedup key to exactly 60 chars of [a-z0-9-], so the value always
// fits TOPdesk's field and needs no FIQL escaping inside a quoted selector.
func ExternalNumber(dedupKey string) string {
	return externalPrefix + hashKey(dedupKey, externalNumberMax-len(externalPrefix))
}

func hashKey(key string, n int) string {
	sum := sha256.Sum256([]byte(key))
	h := hex.EncodeToString(sum[:])
	if n < len(h) {
		return h[:n]
	}
	return h
}

// truncateRunes cuts on a rune boundary, because briefDescription counts characters and a
// split multi-byte sequence would be rejected as invalid text.
func truncateRunes(s string, n int) string {
	r := []rune(strings.Join(strings.Fields(s), " "))
	if len(r) <= n {
		return string(r)
	}
	return string(r[:n-1]) + "…"
}

// htmlText escapes alert text before it enters a TOPdesk action or request, which render a small
// HTML subset; the only markup that survives is the line break this adds.
func htmlText(s string) string {
	return strings.ReplaceAll(html.EscapeString(s), "\n", "<br>")
}

// remoteState maps an incident to the host's vocabulary. TOPdesk fills operator with the
// operator group on create, so only a person (status "operator") counts as acknowledging.
func remoteState(inc tdIncident, ackStatus string) (incident.RemoteState, string) {
	assignee := ""
	if inc.Operator != nil && inc.Operator.Status == "operator" {
		assignee = inc.Operator.Name
	}
	switch {
	case inc.ArchivingReason != nil && (inc.ArchivingReason.ID != "" || inc.ArchivingReason.Name != ""):
		return incident.RemoteCancelled, assignee
	case inc.Closed:
		return incident.RemoteClosed, assignee
	case inc.Completed:
		return incident.RemoteResolved, assignee
	case assignee != "":
		return incident.RemoteAcknowledged, assignee
	case ackStatus != "" && inc.ProcessingStatus != nil && strings.EqualFold(inc.ProcessingStatus.Name, ackStatus):
		return incident.RemoteAcknowledged, assignee
	default:
		return incident.RemoteOpen, assignee
	}
}
