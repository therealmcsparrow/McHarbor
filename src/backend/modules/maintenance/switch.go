// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package maintenance

import (
	"context"
	"errors"

	maintc "github.com/therealmcsparrow/mcharbor/core/contracts/maintenance"
)

// switchAdapter is the maintenance.Switch a planned job (an environment migration) holds alerts with.
type switchAdapter struct{ svc *Service }

// NewSwitch returns the Switch over svc; it never drains, because the caller stops its own workloads.
func NewSwitch(svc *Service) maintc.Switch { return switchAdapter{svc: svc} }

// Enter starts maintenance unless one is already active, which it leaves untouched.
func (a switchAdapter) Enter(ctx context.Context, envID, reason, actor string) (bool, error) {
	prior, err := a.svc.Get(ctx, envID)
	if err != nil {
		return false, err
	}
	if prior != nil {
		return false, nil
	}
	if _, err := a.svc.Enter(ctx, Actor{Username: actor}, nil, envID, EnterRequest{Reason: reason}); err != nil {
		return false, err
	}
	return true, nil
}

// Exit ends maintenance; an environment that is not in maintenance is already where the caller wants it.
func (a switchAdapter) Exit(ctx context.Context, envID, actor string) error {
	if _, err := a.svc.Exit(ctx, Actor{Username: actor}, envID); err != nil && !errors.Is(err, ErrNotActive) {
		return err
	}
	return nil
}
