// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package alerts

import (
	"context"
	"fmt"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/alerting"
	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
)

// secretExpiryHorizon is how far ahead the expiring condition looks. A rule's threshold is in
// days and compared by the host, so the source reports everything a sane threshold could reach.
const secretExpiryHorizon = 365 * 24 * time.Hour

// secretLifecycle reports the vault's rotation and expiry state through core/secrets, one subject
// per secret, system secrets excluded. Rotating or re-dating a secret drops it from the list,
// which resolves the alert.
func (s *platformSource) secretLifecycle(ctx context.Context, condition string) ([]alerting.AlertObservation, error) {
	now := s.clock().UTC()
	due, err := coresecrets.NewService(s.db, nil, nil).LifecycleDue(ctx, now, secretExpiryHorizon)
	if err != nil {
		return nil, fmt.Errorf("listing secret lifecycle: %w", err)
	}
	want := map[string]string{
		conditionSecretRotationDue: coresecrets.DueRotation,
		conditionSecretExpiring:    coresecrets.DueExpiring,
		conditionSecretExpired:     coresecrets.DueExpired,
	}[condition]
	out := make([]alerting.AlertObservation, 0, len(due))
	// Alerts reach channels, not people with folder grants, so a secret in a restricted folder is
	// never named: they are folded into one subject that carries a count and nothing else.
	restricted := 0
	var soonest time.Time
	for _, d := range due {
		if d.Kind != want {
			continue
		}
		if d.Restricted {
			restricted++
			if soonest.IsZero() || d.At.Before(soonest) {
				soonest = d.At
			}
			continue
		}
		obs := alerting.AlertObservation{
			SubjectID:   d.ID,
			SubjectName: d.Name,
			Active:      true,
			ValueLabel:  d.At.Format(time.RFC3339),
			Context:     map[string]string{"scope": d.Scope, "environment": d.EnvironmentID, "due": d.At.Format(time.RFC3339)},
		}
		if want == coresecrets.DueExpiring {
			days := int(d.At.Sub(now).Hours() / 24)
			obs.Value = float64(days)
			obs.ValueLabel = fmt.Sprintf("%d days", days)
		}
		out = append(out, obs)
	}
	if restricted > 0 {
		obs := alerting.AlertObservation{
			SubjectID:   restrictedSubjectID,
			SubjectName: fmt.Sprintf("%d secrets in restricted folders", restricted),
			Active:      true,
			ValueLabel:  fmt.Sprintf("%d secrets", restricted),
			Context:     map[string]string{"scope": "", "environment": "", "due": ""},
		}
		if want == coresecrets.DueExpiring {
			days := int(soonest.Sub(now).Hours() / 24)
			obs.Value = float64(days)
			obs.ValueLabel = fmt.Sprintf("%d secrets, soonest in %d days", restricted, days)
		}
		out = append(out, obs)
	}
	return out, nil
}

// restrictedSubjectID is the one subject the restricted-folder summary fires under.
const restrictedSubjectID = "secrets-in-restricted-folders"
