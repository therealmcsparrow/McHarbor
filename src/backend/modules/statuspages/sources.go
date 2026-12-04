// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package statuspages

import (
	"context"
	"time"

	spc "github.com/therealmcsparrow/mcharbor/core/contracts/statuspage"
)

// HealthSource reads container health history. It is a consumer-side interface
// because this module may not import the containers module.
type HealthSource interface {
	// Health returns, for each target, the current state and the last days of samples.
	Health(ctx context.Context, targets []Target, days int, now time.Time) ([]TargetHealth, error)
}

// IncidentSource reads incidents from the incidents module through its contract.
type IncidentSource = spc.IncidentSource
