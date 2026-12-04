// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cluster

import (
	"context"

	"github.com/therealmcsparrow/mcharbor/core/nodelink"
)

// PeerSource offers a plugin trigger fire on a node that does not lead the workflow trigger
// to the live peers reg's heartbeats know; only the leader accepts it.
func PeerSource(reg *Registry) nodelink.PeerSource {
	return func(ctx context.Context) ([]nodelink.Peer, error) {
		instances, err := reg.ListLive(ctx)
		if err != nil {
			return nil, err
		}
		peers := make([]nodelink.Peer, 0, len(instances))
		for _, in := range instances {
			if in.Alive && !in.Self {
				peers = append(peers, nodelink.Peer{NodeID: in.ID, AdvertiseURL: in.AdvertiseURL})
			}
		}
		return peers, nil
	}
}
