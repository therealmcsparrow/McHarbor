// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"time"

	spc "github.com/therealmcsparrow/mcharbor/core/contracts/statuspage"
	"github.com/therealmcsparrow/mcharbor/core/hooks"
)

// startClusterBridge shares the hook events every cluster node must see over the node
// link. This list is the whole opt-in: an event not shared here never leaves the node. On
// a single node the link has no peer to send to, so nothing changes there.
func (p *platform) startClusterBridge() {
	bridge, err := hooks.NewBridge(p.bus, p.nodeLink.NodeID(), p.nodeLink, hooks.WithBridgeLogger(p.logger))
	if err != nil {
		p.logger.Warn("cluster event bridge not started; shared events stay on this node", "error", err)
		return
	}
	p.onClose(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := bridge.Close(ctx); err != nil {
			p.logger.Warn("cluster event bridge did not stop", "error", err, "dropped", bridge.Dropped())
		}
	})
	if err := hooks.ShareEvent(bridge, spc.CacheInvalidatedEvent); err != nil {
		p.logger.Warn("cluster event not shared", "event", spc.CacheInvalidatedEvent.Name(), "error", err)
	}
	p.nodeLink.SetClusterEventReceiver(bridge)
}
