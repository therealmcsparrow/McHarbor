// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package incidents

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	spc "github.com/therealmcsparrow/mcharbor/core/contracts/statuspage"
)

// statusPageIncidents answers a public status page from the incident store.
type statusPageIncidents struct{ store *Store }

// NewStatusPageSource returns the incidents a status page shows for its targets.
func NewStatusPageSource(db *sql.DB) spc.IncidentSource {
	return statusPageIncidents{store: NewStore(db)}
}

// Incidents lists the incidents of each target's environment and keeps those that name the
// target: a container by name, a stack by name, and any other kind (a service a plugin
// declares) by the subject type and id the plugin raised the incident against.
func (s statusPageIncidents) Incidents(ctx context.Context, targets []spc.Target, since time.Time) ([]spc.TargetIncident, error) {
	byEnv := map[string][]Incident{}
	var out []spc.TargetIncident
	for _, t := range targets {
		list, ok := byEnv[t.EnvironmentID]
		if !ok {
			var err error
			list, _, err = s.store.List(ctx, t.EnvironmentID, "", 1, 500)
			if err != nil {
				return nil, fmt.Errorf("listing incidents: %w", err)
			}
			byEnv[t.EnvironmentID] = list
		}
		for _, in := range list {
			if in.LastSignalAt < since.UTC().Format(time.RFC3339) || !incidentTouches(in, t) {
				continue
			}
			out = append(out, spc.TargetIncident{
				Index: t.Index, Resolved: in.Status == StatusResolved,
				StartedAt: in.FirstSignalAt, ResolvedAt: in.ResolvedAt,
			})
		}
	}
	return out, nil
}

// incidentTouches reports whether an incident is about a status page target. A host incident
// (no source) matches a container or stack target; a plugin incident matches only a target of
// the subject type it was raised against, in the same environment, with the same subject id, so a
// VM and a container that share a name never answer for each other.
func incidentTouches(in Incident, t spc.Target) bool {
	switch t.Kind {
	case spc.KindContainer:
		return in.Source == "" && in.SubjectName == t.Ref
	case spc.KindStack:
		return in.Source == "" && in.StackName == t.Ref
	default:
		return in.Source != "" && in.SubjectType == t.Kind && in.EnvID == t.EnvironmentID && in.SubjectID == t.Ref
	}
}
