// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package container_backups

import (
	"context"
	"fmt"
	"log/slog"

	containersc "github.com/therealmcsparrow/mcharbor/core/contracts/containers"
	"github.com/therealmcsparrow/mcharbor/core/hooks"
)

// SubscribeRelink relinks svc's backups and restores on container.state_changed: a
// recreated container gets a new id under its old name, and the relink keeps its backups
// attached without anyone opening the page.
func SubscribeRelink(bus *hooks.Bus, svc *Service, logger *slog.Logger) error {
	_, err := hooks.Subscribe(bus, containersc.StateChangedEvent, func(ctx context.Context, ev containersc.StateChanged) {
		n, err := svc.RelinkContainer(ctx, ev.EnvironmentID, ev.ContainerID, ev.Name)
		if err != nil {
			logger.Warn("container backup relink on event failed", "env", ev.EnvironmentID, "name", ev.Name, "action", ev.Action, "error", err)
			return
		}
		if n > 0 {
			logger.Info("container backups relinked to recreated container", "env", ev.EnvironmentID, "name", ev.Name, "id", ev.ContainerID, "rows", n)
		}
	})
	if err != nil {
		return fmt.Errorf("subscribing to %s: %w", containersc.StateChangedEvent.Name(), err)
	}
	return nil
}
