// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package availabilityread is the contract through which a consumer reads the availability
// store: which subjects of a type exist in an environment, and how each one fared per day.
// It is separate from the recorder contract so no plugin build depends on it.
//
// Layer: platform.
package availabilityread

import (
	"context"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/module"
)

// Subject is one subject a plugin reports and still reports now, as the editor lists it.
type Subject struct {
	ID   string
	Name string
}

// Ref names one subject whose history is wanted; Index is the caller's own position for it.
type Ref struct {
	Index         int
	EnvironmentID string
	SubjectType   string
	SubjectID     string
}

// Day is one UTC day of a subject's history in seconds per observed status; time no span
// covers, and time spent unknown, is in none of them.
type Day struct {
	Date            string
	UpSeconds       int64
	DegradedSeconds int64
	DownSeconds     int64
}

// Health is a subject's status now (up, degraded, down or unknown) and its recent days.
type Health struct {
	Index   int
	Current string
	Days    []Day
}

// Allowance is one SLA figure of a subject: the promised percentage, the measured one, and
// how much of the time the promise leaves free was used over the whole window.
type Allowance struct {
	Target         float64
	Percent        float64
	AllowedSeconds int64
	UsedSeconds    int64
}

// SLA is a subject against its targets. Uptime counts running time, degraded included, and
// Availability only healthy time; a figure with no target or no observed time is nil.
type SLA struct {
	Index        int
	Uptime       *Allowance
	Availability *Allowance
}

// Reader reads the availability store. Both calls answer for any subject type; the caller
// decides whether a type is declared and whether its user may read it.
type Reader interface {
	// Subjects lists the subjects of subjectType in environmentID that are open now, ordered
	// by name then id, at most limit of them.
	Subjects(ctx context.Context, environmentID, subjectType string, limit int) ([]Subject, error)
	// Health returns one Health per ref, in order, covering the last days UTC days up to now.
	// A subject with no history or no open span reads as unknown with no days.
	Health(ctx context.Context, refs []Ref, days int, now time.Time) ([]Health, error)
	// SLA returns one SLA per ref, in order, over the same UTC days Health covers.
	SLA(ctx context.Context, refs []Ref, days int, now time.Time) ([]SLA, error)
}

// ReaderKey names the reader in a module plan; the availability module provides it.
var ReaderKey = module.NewKey[Reader]("availability.reader")
