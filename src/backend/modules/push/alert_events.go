// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package push

import (
	"context"
	"fmt"

	"github.com/therealmcsparrow/mcharbor/core/alertnotice"
	"github.com/therealmcsparrow/mcharbor/core/hooks"
)

// SubscribeAlerts delivers every alert.state_changed to the on-call PWA through NotifyAlert.
func (s *Service) SubscribeAlerts(bus *hooks.Bus) error {
	_, err := hooks.Subscribe(bus, alertnotice.Event, func(_ context.Context, n alertnotice.Notice) {
		s.NotifyAlert(n)
	})
	if err != nil {
		return fmt.Errorf("subscribing to %s: %w", alertnotice.Event.Name(), err)
	}
	return nil
}
