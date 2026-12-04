// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package maintenance holds the per-environment maintenance flag, its timed and scheduled
// windows and the optional drain that moves guests and services off the host first.
package maintenance

// Source values record how maintenance began.
const (
	// SourceManual is maintenance an operator started.
	SourceManual = "manual"
	// SourceSchedule is maintenance a scheduled window started.
	SourceSchedule = "schedule"
)

// MaxReasonLength bounds the free-text reason so it fits an audit row and a ticket title.
const MaxReasonLength = 500

// State is one environment's maintenance flag. An environment with no row is not in maintenance.
type State struct {
	EnvironmentID   string       `json:"environmentId"`
	EnvironmentName string       `json:"environmentName"`
	Reason          string       `json:"reason"`
	Until           string       `json:"until,omitempty"`
	Drain           bool         `json:"drain"`
	DrainReport     *DrainReport `json:"drainReport,omitempty"`
	// RestoreReport is set only on the state an exit returns: what the plugins undid when maintenance ended.
	RestoreReport *DrainReport `json:"restoreReport,omitempty"`
	// DrainedByID and DrainedByName are the operator the drain ran as, so an automatic exit can
	// call the plugins' restore routes as the same identity.
	DrainedByID string `json:"-"`
	// DrainSkipped says why a scheduled window that asked for a drain started without one.
	DrainSkipped  string `json:"-"`
	DrainedByName string `json:"-"`
	Source        string `json:"source"`
	WindowID      string `json:"windowId,omitempty"`
	TicketKey     string `json:"ticketKey,omitempty"`
	StartedBy     string `json:"startedBy"`
	StartedAt     string `json:"startedAt"`
}

// EnterRequest is the body of a request to start maintenance.
type EnterRequest struct {
	Reason string `json:"reason"`
	// Until is an RFC 3339 time at which maintenance ends by itself; empty means it stays until turned off.
	Until string `json:"until,omitempty"`
	// Drain asks every plugin that declares a maintenance-drain to move its guests or services away first.
	Drain bool `json:"drain"`
}

// Window is a recurring maintenance window: Cron says when it opens, DurationMinutes how long it lasts.
type Window struct {
	ID              string `json:"id"`
	EnvironmentID   string `json:"environmentId"`
	Name            string `json:"name"`
	Cron            string `json:"cron"`
	DurationMinutes int    `json:"durationMinutes"`
	Reason          string `json:"reason"`
	Enabled         bool   `json:"enabled"`
	CreatedBy       string `json:"createdBy"`
	// CreatedByID is the operator a scheduled drain runs as; it is never sent to a client.
	CreatedByID string `json:"-"`
	// Drain asks the window's start to drain the environment first, as its creator.
	Drain     bool   `json:"drain"`
	NextRunAt string `json:"nextRunAt,omitempty"`
	CreatedAt string `json:"createdAt"`
}

// WindowRequest is the body of a request to create a window.
type WindowRequest struct {
	Name            string `json:"name"`
	Cron            string `json:"cron"`
	DurationMinutes int    `json:"durationMinutes"`
	Reason          string `json:"reason"`
	Enabled         bool   `json:"enabled"`
	Drain           bool   `json:"drain"`
}

// Actor is who caused a transition; a scheduled start or an automatic exit is the system.
type Actor struct {
	ID       string
	Username string
}

// SystemActor is the actor of a transition no operator caused.
var SystemActor = Actor{Username: "system"}

// DrainItem is one guest or service a plugin would move.
type DrainItem struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Movable bool   `json:"movable"`
	Target  string `json:"target,omitempty"`
	Reason  string `json:"reason,omitempty"`
}

// SubjectPlan is one plugin's answer to a drain preview.
type SubjectPlan struct {
	SubjectType string      `json:"subjectType"`
	Plugin      string      `json:"plugin"`
	LabelKey    string      `json:"labelKey"`
	LabelNS     string      `json:"labelNs"`
	Items       []DrainItem `json:"items"`
	Error       string      `json:"error,omitempty"`
}

// DrainPlan aggregates every declaring plugin's preview.
type DrainPlan struct {
	Subjects []SubjectPlan `json:"subjects"`
}

// MovedItem is one guest or service a drain moved.
type MovedItem struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Target string `json:"target"`
}

// FailedItem is one guest or service a drain could not move; Reason is shown to the operator verbatim.
type FailedItem struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

// SubjectResult is one plugin's outcome of a drain, or the error that kept it from running.
type SubjectResult struct {
	SubjectType string       `json:"subjectType"`
	Plugin      string       `json:"plugin"`
	LabelKey    string       `json:"labelKey"`
	LabelNS     string       `json:"labelNs"`
	Moved       []MovedItem  `json:"moved"`
	Failed      []FailedItem `json:"failed"`
	Error       string       `json:"error,omitempty"`
}

// DrainReport is what a drain moved and what it could not, kept on the maintenance state.
type DrainReport struct {
	RanAt    string          `json:"ranAt"`
	Subjects []SubjectResult `json:"subjects"`
}
