// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package availability

import (
	"regexp"
	"time"
)

// The four statuses a span carries. Every source maps its own vocabulary onto them, so
// the uptime arithmetic is the same for a container, an environment and a pod.
const (
	StatusUp       = "up"
	StatusDegraded = "degraded"
	StatusDown     = "down"
	StatusUnknown  = "unknown"
)

// The host's own subject types. A plugin declares any other through its
// availability-source capability and may never claim one of these.
const (
	SubjectContainer   = "container"
	SubjectEnvironment = "environment"
)

// timeLayout is fixed-width UTC with nanoseconds, so string order is time order in every
// database and two events inside one second keep their order.
const timeLayout = "2006-01-02T15:04:05.000000000Z"

// subjectTypeRE is the grammar of a subject type, the same token grammar capabilities use.
var subjectTypeRE = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)

// Subject identifies what a span is about. InstanceID is the concrete object behind a
// stable name (a container id), so a late event about a replaced instance is ignored.
type Subject struct {
	EnvironmentID string
	Type          string
	ID            string
	Name          string
	GroupKey      string
	InstanceID    string
}

// Span is one stretch of time a subject spent in one status. EndedAt is nil while open.
type Span struct {
	ID            string  `json:"id"`
	EnvironmentID string  `json:"environmentId"`
	SubjectType   string  `json:"subjectType"`
	SubjectID     string  `json:"subjectId"`
	SubjectName   string  `json:"subjectName"`
	GroupKey      string  `json:"groupKey"`
	Status        string  `json:"status"`
	Detail        string  `json:"detail"`
	StartedAt     string  `json:"startedAt"`
	EndedAt       *string `json:"endedAt,omitempty"`
}

// Uptime is the time a subject spent in each status inside a window, and the two
// percentages derived from it. Unknown time is excluded from both denominators.
//
// ObservedSeconds is the up, degraded and down time the percentages are a share of;
// UntrackedSeconds is the elapsed window no span covers (before history began, or a
// renamed subject), and TrackedSince is where the window's history starts, an unknown
// span included: tracked means a span covers it, observed means its status was read.
type Uptime struct {
	From                string   `json:"from"`
	To                  string   `json:"to"`
	AvailabilityPercent *float64 `json:"availabilityPercent"`
	HealthPercent       *float64 `json:"healthPercent"`
	UpSeconds           int64    `json:"upSeconds"`
	DegradedSeconds     int64    `json:"degradedSeconds"`
	DownSeconds         int64    `json:"downSeconds"`
	UnknownSeconds      int64    `json:"unknownSeconds"`
	ObservedSeconds     int64    `json:"observedSeconds"`
	UntrackedSeconds    int64    `json:"untrackedSeconds"`
	TrackedSince        string   `json:"trackedSince,omitempty"`
	Transitions         int      `json:"transitions"`
	FirstSeen           string   `json:"firstSeen,omitempty"`
}

// TimelineBucket is one fixed-width slice of a window, coloured by the worst status
// seen inside it; Status is empty when no span covers it (before history began).
type TimelineBucket struct {
	From   string `json:"from"`
	To     string `json:"to"`
	Status string `json:"status"`
	Detail string `json:"detail,omitempty"`
}

// Timeline is the bucketed history of one subject.
type Timeline struct {
	SubjectType string           `json:"subjectType"`
	SubjectID   string           `json:"subjectId"`
	From        string           `json:"from"`
	To          string           `json:"to"`
	Buckets     []TimelineBucket `json:"buckets"`
}

// SubjectSummary is one row of the subjects list: what a subject is doing now and how
// available it was over the last day, week and month.
type SubjectSummary struct {
	SubjectType   string   `json:"subjectType"`
	SubjectID     string   `json:"subjectId"`
	SubjectName   string   `json:"subjectName"`
	GroupKey      string   `json:"groupKey"`
	Status        string   `json:"status"`
	Detail        string   `json:"detail"`
	Since         string   `json:"since"`
	Uptime24h     *float64 `json:"uptime24h"`
	Uptime7d      *float64 `json:"uptime7d"`
	Uptime30d     *float64 `json:"uptime30d"`
	FirstSeen     string   `json:"firstSeen"`
	EnvironmentID string   `json:"environmentId"`
}

// SubjectType is one subject type the API can answer for, with the i18n label a plugin
// declared for it; the host's own types carry an empty LabelNS.
type SubjectType struct {
	Type     string `json:"type"`
	LabelKey string `json:"labelKey"`
	LabelNS  string `json:"labelNs"`
	// Plugin is the declaring plugin, read from its capability; empty for a host type.
	Plugin string `json:"plugin,omitempty"`
}

// Settings is the module's one operator setting.
type Settings struct {
	RetentionDays int `json:"retentionDays"`
}

func formatTime(t time.Time) string { return t.UTC().Format(timeLayout) }

// parseTime reads the fixed-width layout and any RFC 3339 form, so a row written with
// whole seconds before timestamps carried nanoseconds still reads.
func parseTime(s string) (time.Time, error) {
	if t, err := time.Parse(timeLayout, s); err == nil {
		return t, nil
	}
	return time.Parse(time.RFC3339Nano, s)
}

func validStatus(s string) bool {
	switch s {
	case StatusUp, StatusDegraded, StatusDown, StatusUnknown:
		return true
	}
	return false
}
