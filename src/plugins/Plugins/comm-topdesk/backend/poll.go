// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"sync"

	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/incident"
)

const pollConcurrency = 4

// Poll reads each open incident by id with at most pollConcurrency calls in flight, because
// TOPdesk asks integrations not to burst and documents no batch read by id. A failed read drops
// only its own incident: the host discards a whole batch on a returned error.
func (c *Client) Poll(ctx context.Context, raw map[string]string, refs []incident.Ref) ([]incident.RemoteStatus, error) {
	cfg, err := parseConfig(raw)
	if err != nil {
		return nil, err
	}
	type result struct {
		st  incident.RemoteStatus
		ok  bool
		err error
	}
	results := make([]result, len(refs))
	sem := make(chan struct{}, pollConcurrency)
	var wg sync.WaitGroup
	for i, ref := range refs {
		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
		}
		if ctx.Err() != nil {
			break
		}
		wg.Add(1)
		go func(i int, ref incident.Ref) {
			defer wg.Done()
			defer func() { <-sem }()
			inc, err := c.get(ctx, cfg, ref.ExternalID)
			switch {
			case errors.Is(err, incident.ErrNotFound):
				results[i] = result{ok: true, st: incident.RemoteStatus{Ref: ref, State: incident.RemoteCancelled, Note: "deleted in TOPdesk", UpdatedAt: c.now().UTC()}}
			case err != nil:
				results[i].err = err
			default:
				results[i] = result{ok: true, st: c.status(cfg, inc)}
			}
		}(i, ref)
	}
	wg.Wait()
	var out []incident.RemoteStatus
	var firstErr error
	for _, r := range results {
		switch {
		case r.ok:
			out = append(out, r.st)
		case r.err != nil && firstErr == nil:
			firstErr = r.err
		}
	}
	if len(out) == 0 && firstErr != nil {
		return nil, firstErr
	}
	if err := ctx.Err(); err != nil && len(out) == 0 {
		return nil, err
	}
	return out, nil
}
