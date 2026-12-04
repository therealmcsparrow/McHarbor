// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package maintenance

import (
	"context"
	"fmt"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/audit"
)

// schedulerInterval is how often timed maintenance is checked for expiry and windows for their cron.
const schedulerInterval = 30 * time.Second

// Run ends expired maintenance and opens scheduled windows until ctx ends. It is safe on every
// cluster node at once: an exit deletes the row only once, and a window fires once per minute.
func (s *Service) Run(ctx context.Context) {
	go func() { // goroutine lifecycle: exits when ctx (the app's background context) is cancelled
		ticker := time.NewTicker(schedulerInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case t := <-ticker.C:
				s.Tick(ctx, t)
			}
		}
	}()
}

// Tick runs one scheduler pass at now; tests call it directly.
func (s *Service) Tick(ctx context.Context, now time.Time) {
	for _, st := range s.ExpireDue(ctx) {
		s.auditSystem(ctx, audit.Entry{
			Action: "maintenance_exit", Severity: "info", EntityType: "environment",
			EntityID: st.EnvironmentID, EntityName: st.EnvironmentName, EnvironmentID: st.EnvironmentID,
			Details: fmt.Sprintf("Maintenance ended automatically at its end time %s", st.Until),
		})
		s.auditRestore(ctx, st)
	}
	for _, st := range s.FireWindows(ctx, now) {
		severity, details := "info", fmt.Sprintf("Scheduled maintenance window %s started until %s", st.WindowID, st.Until)
		if st.DrainSkipped != "" {
			severity, details = "warning", details+"; "+st.DrainSkipped
		} else if st.DrainReport != nil {
			details += fmt.Sprintf("; drain as %s moved %d, %d could not move", st.DrainedByName, st.DrainReport.Moves(), st.DrainReport.Failures())
			if st.DrainReport.Failures() > 0 {
				severity = "warning"
			}
		}
		s.auditSystem(ctx, audit.Entry{
			Action: "maintenance_enter", Severity: severity, EntityType: "environment",
			EntityID: st.EnvironmentID, EntityName: st.EnvironmentName, EnvironmentID: st.EnvironmentID,
			Details: details,
		})
	}
}

func (s *Service) auditSystem(ctx context.Context, e audit.Entry) {
	if s.audit == nil {
		return
	}
	if err := s.audit.RecordContext(ctx, "", SystemActor.Username, e); err != nil {
		s.logger.Warn("maintenance: writing the audit entry failed", "action", e.Action, "error", err)
	}
}

// auditRestore records what an automatic exit's restore did, at warning severity when it failed.
func (s *Service) auditRestore(ctx context.Context, st State) {
	if st.RestoreReport == nil {
		return
	}
	s.auditSystem(ctx, RestoreAuditEntry(st))
}
