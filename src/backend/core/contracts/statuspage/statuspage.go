// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package statuspage is the contract a public status page reads incidents through:
// the incidents module answers for the page's targets, and neither module imports the other.
//
// Layer: platform.
package statuspage

import (
	"context"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/module"
)

// Item kinds a page can show.
const (
	KindStack     = "stack"
	KindContainer = "container"
)

// Target is one item of a page, resolved to an environment and a stack or container reference.
type Target struct {
	Index         int
	Kind          string
	EnvironmentID string
	Ref           string
}

// TargetIncident is an incident touching a target.
type TargetIncident struct {
	Index      int
	Resolved   bool
	StartedAt  string
	ResolvedAt string
}

// IncidentSource returns the incidents touching any target that started or were open since since.
type IncidentSource interface {
	Incidents(ctx context.Context, targets []Target, since time.Time) ([]TargetIncident, error)
}

// Key names the incident source in a module plan; main.go builds it from the incidents module.
var Key = module.NewKey[IncidentSource]("statuspage.incidents")
