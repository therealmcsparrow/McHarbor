// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package updates

import (
	"context"
	"errors"
	"testing"

	containersc "github.com/therealmcsparrow/mcharbor/core/contracts/containers"
	"github.com/therealmcsparrow/mcharbor/core/hooks"
)

// TestImagePulledEventQueuesAScopedCheck checks an image.pulled on the bus reaches the
// runner the way the activity collector's listener used to call it directly, and that a
// subscription without a bus is refused by name.
func TestImagePulledEventQueuesAScopedCheck(t *testing.T) {
	f := newWebhookFixture(t, WebhookGeneric, true)
	if err := SubscribeImagePulls(nil, f.runner); !errors.Is(err, hooks.ErrNoBus) {
		t.Fatalf("nil bus: %v, want hooks.ErrNoBus", err)
	}
	bus := hooks.NewBus()
	if err := SubscribeImagePulls(bus, f.runner); err != nil {
		t.Fatal(err)
	}
	hooks.Publish(bus, containersc.ImagePulledEvent, containersc.ImagePulled{EnvironmentID: "env1", Ref: "nginx:1.27", Action: "pull"})
	if err := bus.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	f.runner.Wait()
	if got := f.targets.appliedIDs(); len(got) != 1 {
		t.Fatalf("image.pulled for env1 nginx:1.27 must check once, applied=%v", got)
	}
}
