// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"log/slog"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/hooks"
)

// newHookBus builds the host-owned hook bus modules contribute filters and domain-event
// subscribers to, and the close func main defers. main defers it after the self-restart
// defer, so it runs after every service a later defer stops and drains what they published.
func newHookBus(logger *slog.Logger) (*hooks.Bus, func()) {
	bus := hooks.NewBus(hooks.WithLogger(logger))
	return bus, func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := bus.Close(ctx); err != nil {
			logger.Warn("hook bus did not drain before shutdown", "error", err, "dropped", bus.Dropped())
		}
	}
}
