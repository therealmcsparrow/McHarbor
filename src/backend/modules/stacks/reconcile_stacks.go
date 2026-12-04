// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/selfguard"
)

// ReconcileStacks is the reconciler's stack half over Service, so a redeploy takes the
// path a person's click would, secret resolution and McHarbor's own stack included.
type ReconcileStacks struct {
	Stacks *Service
}

// NewReconcileStacks returns svc as the reconciler's stack actions.
func NewReconcileStacks(svc *Service) ReconcileStacks { return ReconcileStacks{Stacks: svc} }

// StackUp runs compose up for a stack McHarbor manages. A stack that runs McHarbor is
// redeployed only for an operator holding host_self.manage.
func (a ReconcileStacks) StackUp(ctx context.Context, stack string) error {
	targets, err := a.Stacks.TargetsMcHarbor(ctx, "", stack)
	if err != nil {
		return fmt.Errorf("checking whether stack %s runs McHarbor: %w", stack, err)
	}
	if targets {
		if err := selfguard.RequireAttended(ctx, i18n.ErrHostSelfStackRequired, "stack", nil); err != nil {
			slog.Warn("reconciler: refused to redeploy a stack that runs McHarbor", "stack", stack, "error", err)
			return err
		}
	}
	res := a.Stacks.Up(ctx, stack)
	if res == nil || !res.Success {
		msg := "compose up failed"
		if res != nil && strings.TrimSpace(res.Error) != "" {
			msg = res.Error
		}
		return errors.New(msg)
	}
	return nil
}
