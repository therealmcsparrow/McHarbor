// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cluster

import (
	"context"

	clusterc "github.com/therealmcsparrow/mcharbor/core/contracts/cluster"
)

// Service is looked up as "cluster" by reporting modules that know only
// core/contracts/cluster, so it must keep satisfying Provider.
var _ clusterc.Provider = (*Service)(nil)

// Info returns the read-only readiness and membership view that health,
// compliance and support report on without importing this module.
func (s *Service) Info() clusterc.Readiness { return infoView{s: s} }

// infoView converts this module's types to the cluster contract's at the boundary, so
// the OpenAPI schemas keep naming Cluster.ReadyCheck and Cluster.Instance.
type infoView struct{ s *Service }

func (v infoView) Ready(ctx context.Context) (bool, []clusterc.ReadyCheck) {
	ok, checks := v.s.Ready(ctx)
	out := make([]clusterc.ReadyCheck, len(checks))
	for i, c := range checks {
		out[i] = clusterc.ReadyCheck(c)
	}
	return ok, out
}

func (v infoView) Membership() clusterc.Membership {
	reg := v.s.Registry()
	if reg == nil {
		return nil
	}
	return membershipView{Registry: reg}
}

// membershipView is a Registry whose List answers in clusterc.Instance.
type membershipView struct{ *Registry }

func (m membershipView) List(ctx context.Context) ([]clusterc.Instance, error) {
	nodes, err := m.Registry.List(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]clusterc.Instance, len(nodes))
	for i, n := range nodes {
		out[i] = clusterc.Instance(n)
	}
	return out, nil
}
