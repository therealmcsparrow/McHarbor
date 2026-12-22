// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package alerts

import (
	"context"
	"fmt"

	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/alerting"
)

// sealedStorageUnavailable reports every TPM environment whose sealed root the secrets module's
// monitor last found missing, one subject per environment. The monitor writes the state once per
// transition, so the subject is steady during an outage (one alert) and gone after recovery (resolved).
func (s *platformSource) sealedStorageUnavailable(ctx context.Context) ([]alerting.AlertObservation, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT s.env_id, COALESCE(e.name, ''), s.root
		  FROM sealed_storage_envs s
		  LEFT JOIN environments e ON e.id = s.env_id
		 WHERE s.mode = 'tpm' AND s.verified_state = 'unavailable'
		 ORDER BY s.env_id LIMIT 1000`)
	if err != nil {
		return nil, fmt.Errorf("listing unavailable sealed storage: %w", err)
	}
	defer rows.Close() //nolint:errcheck // a close failure after a full read changes nothing
	var out []alerting.AlertObservation
	for rows.Next() {
		var id, name, root string
		if err := rows.Scan(&id, &name, &root); err != nil {
			return nil, fmt.Errorf("reading unavailable sealed storage: %w", err)
		}
		if name == "" {
			name = id
		}
		out = append(out, alerting.AlertObservation{
			SubjectID:   id,
			SubjectName: name,
			Active:      true,
			ValueLabel:  "not available",
			Context:     map[string]string{"environment": id, "root": root},
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading unavailable sealed storage: %w", err)
	}
	return out, nil
}
