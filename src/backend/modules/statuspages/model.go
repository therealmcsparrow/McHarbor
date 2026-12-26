// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package statuspages serves operator-defined public status pages: a read-only
// summary of chosen stacks and containers, shown under names the operator typed.
package statuspages

import (
	"time"

	spc "github.com/therealmcsparrow/mcharbor/core/contracts/statuspage"
)

// Item kinds a page can show; the incident source matches on them too.
const (
	KindStack     = spc.KindStack
	KindContainer = spc.KindContainer
)

// Public component and page states, the only values the public projection emits.
const (
	StateOperational = "operational"
	StateDegraded    = "degraded"
	StateOutage      = "outage"
	StateUnknown     = "unknown"
)

// Limits on what an operator may type.
const (
	maxItems         = 50
	maxTitle         = 120
	maxDescription   = 500
	maxDisplayName   = 80
	maxRef           = 255
	uptimeWindowDays = 30
)

// Item is one stack, container or plugin service a page shows. Kind is stack, container
// or a subject type a loaded plugin declares. Only DisplayName ever reaches the public.
type Item struct {
	ID            string `json:"id"`
	Kind          string `json:"kind"`
	EnvironmentID string `json:"environmentId"`
	Ref           string `json:"ref"`
	DisplayName   string `json:"displayName"`
}

// Page is one status page as the operator manages it. Items holds only the entries
// in environments the caller may view; HiddenItems counts the rest, which an update
// leaves untouched.
type Page struct {
	ID            string `json:"id"`
	Slug          string `json:"slug"`
	Title         string `json:"title"`
	Description   string `json:"description"`
	Published     bool   `json:"published"`
	ShowIncidents bool   `json:"showIncidents"`
	// ShowTargets puts the SLA targets and what is left of them on the public page.
	ShowTargets bool   `json:"showTargets"`
	Items       []Item `json:"items"`
	HiddenItems int    `json:"hiddenItems"`
	// CustomHostname is the hostname the page is served on, bound through a hostname provider.
	CustomHostname string `json:"customHostname"`
	HostnameStatus string `json:"hostnameStatus"`
	HostnameDetail string `json:"hostnameDetail"`
	// HostnamePlugin and HostnameEnvironment record who holds the hostname, so a release
	// reaches the same provider; neither is ever sent to a client.
	HostnamePlugin      string `json:"-"`
	HostnameEnvironment string `json:"-"`
	CreatedBy           string `json:"createdBy"`
	CreatedAt           string `json:"createdAt"`
	UpdatedAt           string `json:"updatedAt"`
}

// ItemInput is the writable part of an Item.
type ItemInput struct {
	Kind          string `json:"kind"`
	EnvironmentID string `json:"environmentId"`
	Ref           string `json:"ref"`
	DisplayName   string `json:"displayName"`
}

// PageInput is the body of a create or update.
type PageInput struct {
	Slug          string      `json:"slug"`
	Title         string      `json:"title"`
	Description   string      `json:"description"`
	Published     bool        `json:"published"`
	ShowIncidents bool        `json:"showIncidents"`
	ShowTargets   bool        `json:"showTargets"`
	Items         []ItemInput `json:"items"`
}

// PublishInput is the body of the publish and unpublish toggle.
type PublishInput struct {
	Published bool `json:"published"`
}

// PublicDay is one bar of a component's uptime strip.
type PublicDay struct {
	Date          string   `json:"date"`
	State         string   `json:"state"`
	UptimePercent *float64 `json:"uptimePercent"`
	// DownMinutes and DegradedMinutes are null where only samples exist, as for a stack.
	DownMinutes     *int64 `json:"downMinutes"`
	DegradedMinutes *int64 `json:"degradedMinutes"`
}

// PublicComponent is one service on the public page.
type PublicComponent struct {
	Name          string      `json:"name"`
	State         string      `json:"state"`
	UptimePercent *float64    `json:"uptimePercent"`
	Days          []PublicDay `json:"days"`
	SLA           *PublicSLA  `json:"sla"`
}

// PublicIncident says only which component was disrupted and when; incident text,
// logs and subjects stay inside McHarbor.
type PublicIncident struct {
	Component  string `json:"component"`
	Resolved   bool   `json:"resolved"`
	StartedAt  string `json:"startedAt"`
	ResolvedAt string `json:"resolvedAt,omitempty"`
}

// PublicPage is the whole body of the unauthenticated route. It has no field that
// could carry a host, environment, container id, image or address.
type PublicPage struct {
	Title       string            `json:"title"`
	Description string            `json:"description"`
	State       string            `json:"state"`
	Components  []PublicComponent `json:"components"`
	Incidents   []PublicIncident  `json:"incidents"`
	GeneratedAt string            `json:"generatedAt"`
}

// Target names one item for the data sources; Index is its position on the page.
type Target = spc.Target

// DaySample is one UTC day of health samples for one target.
type DaySample struct {
	Date      string
	Samples   int
	Running   int
	Unhealthy int
}

// TargetHealth is a target's current state and its recent days.
type TargetHealth struct {
	Index   int
	Current string
	Days    []DaySample
}

// TargetIncident is an incident touching a target.
type TargetIncident = spc.TargetIncident

func utcDay(t time.Time) string { return t.UTC().Format("2006-01-02") }
