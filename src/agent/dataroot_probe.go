// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"slices"
)

// probeRoot is the one-shot probe op, the second phase of a local check: the root a read-only
// validation already passed is bound read-write at its own path, and only a path --verify-bind
// proved to be that bind may take the probe write, so nothing unvalidated is ever written to.
func probeRoot(ctx context.Context, s *dataRootState, body []byte, verified []string) (ProbeResult, error) {
	b, err := decodeBody[ProbeBody](body)
	if err != nil {
		return ProbeResult{}, err
	}
	cleaned, chk := normaliseDataRootPath(b.Path)
	if chk != nil || cleaned != b.Path || !slices.Contains(verified, cleaned) {
		return ProbeResult{}, opErr(dataRootCodeDeniedPath, "probe: "+b.Path+" is not a verified bind")
	}
	fsys, err := s.newFS(s.hostRoot)
	if err != nil {
		return ProbeResult{}, err
	}
	res := ProbeResult{Errors: []Check{}}
	if err := fsys.probeWrite(cleaned); err != nil {
		res.Errors = append(res.Errors, Check{Code: dataRootCodeOf(err), Detail: cleaned})
		return res, nil
	}
	if !b.Throughput {
		return res, nil
	}
	_, free, err := fsys.statfs(cleaned)
	if err != nil {
		s.warn("data root throughput probe: statfs failed", "root", cleaned, "error", err)
		return res, nil
	}
	size := dataRootProbeSize(free)
	if size == 0 {
		return res, nil
	}
	m, err := s.mover()
	if err != nil {
		return ProbeResult{}, err
	}
	bps, err := m.probe(ctx, cleaned, size)
	switch {
	case ctx.Err() != nil:
		return ProbeResult{}, opErr(dataRootCodeCancelled, "")
	case err != nil:
		s.warn("data root throughput probe failed", "root", cleaned, "error", err)
	default:
		res.ThroughputBps = bps
	}
	return res, nil
}
