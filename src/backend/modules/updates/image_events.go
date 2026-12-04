// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package updates

import (
	"context"
	"fmt"

	containersc "github.com/therealmcsparrow/mcharbor/core/contracts/containers"
	"github.com/therealmcsparrow/mcharbor/core/hooks"
)

// SubscribeImagePulls queues a scoped update check on image.pulled, so the schedule is
// only the fallback; the runner debounces a burst of pulls.
func SubscribeImagePulls(bus *hooks.Bus, r *ContainerRunner) error {
	_, err := hooks.Subscribe(bus, containersc.ImagePulledEvent, func(ctx context.Context, ev containersc.ImagePulled) {
		r.ImagePulled(ctx, ev.EnvironmentID, ev.Ref, ev.Action)
	})
	if err != nil {
		return fmt.Errorf("subscribing to %s: %w", containersc.ImagePulledEvent.Name(), err)
	}
	return nil
}
