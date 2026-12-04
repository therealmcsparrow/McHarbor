// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package statuspages

import (
	"context"

	spc "github.com/therealmcsparrow/mcharbor/core/contracts/statuspage"
	"github.com/therealmcsparrow/mcharbor/core/hooks"
)

// SubscribeClusterInvalidation publishes this node's invalidations on bus and applies the
// ones other nodes send. A nil bus is a single node: forget stays local and synchronous.
func (s *Service) SubscribeClusterInvalidation(bus *hooks.Bus) error {
	if bus == nil {
		return nil
	}
	// Only another node's change is applied here; this node's own forget already ran
	// synchronously, and a second one would abandon renders for nothing.
	if _, err := hooks.Subscribe(bus, spc.CacheInvalidatedEvent, func(ctx context.Context, _ spc.CacheInvalidated) {
		if _, remote := hooks.RemoteOrigin(ctx); remote {
			s.forgetLocal()
		}
	}); err != nil {
		return err
	}
	s.mu.Lock()
	s.bus = bus
	s.mu.Unlock()
	return nil
}
