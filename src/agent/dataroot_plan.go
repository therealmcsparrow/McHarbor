// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
)

// dataRootProbeBytes is the size of the throughput probe written to the new root; the downtime
// estimate is measured, never assumed. A variable so tests use a small one.
var dataRootProbeBytes int64 = 256 << 20

// dataRootProbeSize is the throughput probe for a target with free bytes: a quarter of the free
// space at most, and zero (no probe) below 1 MiB.
func dataRootProbeSize(free int64) int64 {
	size := min(dataRootProbeBytes, free/4)
	if size < 1<<20 {
		return 0
	}
	return size
}

// dataRootPlanMaxItems bounds one plan request; a move lists one item per workload.
const dataRootPlanMaxItems = 1000

// plan measures what moving Items from From to To would take. One item that cannot be
// measured carries its own ErrorCode; a bad root refuses the whole plan.
func (s *dataRootState) plan(ctx context.Context, b PlanBody) (PlanResult, error) {
	if len(b.Items) == 0 || len(b.Items) > dataRootPlanMaxItems {
		return PlanResult{}, opErr(dataRootCodeInvalidPath, "a plan names 1 to 1000 items")
	}
	for _, it := range b.Items {
		if err := checkRel(it.Rel); err != nil {
			return PlanResult{}, err
		}
	}
	from, to, err := s.moveRoots(ctx, b.From, b.To)
	if err != nil {
		return PlanResult{}, err
	}
	m, err := s.mover()
	if err != nil {
		return PlanResult{}, err
	}
	res := PlanResult{Items: make([]PlanItemResult, 0, len(b.Items))}
	for _, it := range b.Items {
		r, err := m.measure(ctx, from, it.Rel)
		if ctx.Err() != nil {
			return PlanResult{}, opErr(dataRootCodeCancelled, "")
		}
		if err != nil {
			r = PlanItemResult{Skipped: []string{}, ErrorCode: dataRootCodeOf(err)}
		}
		r.ID = it.ID
		if taken, err := m.targetExists(to, it.Rel); err == nil {
			r.TargetExists = taken
		} else if r.ErrorCode == "" {
			r.ErrorCode = dataRootCodeOf(err)
		}
		res.Items = append(res.Items, r)
	}
	res.FreeBytes, res.FsType, res.SameFS, err = m.space(from, to)
	if err != nil {
		return PlanResult{}, err
	}
	size := dataRootProbeSize(res.FreeBytes)
	if size == 0 || s.noWriteProbe {
		return res, nil
	}
	bps, err := m.probe(ctx, to, size)
	switch {
	case ctx.Err() != nil:
		return PlanResult{}, opErr(dataRootCodeCancelled, "")
	case err != nil:
		// A read-only view (the helper's /host) cannot take the probe; zero tells the host "not measured".
		s.warn("data root throughput probe failed", "root", to, "error", err)
	default:
		res.ThroughputBps = bps
	}
	return res, nil
}
