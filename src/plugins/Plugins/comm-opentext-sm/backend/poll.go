// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"

	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/incident"
)

const pollConcurrency = 4

// Poll reads each linked incident through the single-record CES GET with four workers, because
// CES cannot filter a list by Id. A missing incident in a batch is dropped and surfaces as
// ErrNotFound when the host polls that link alone; the contract returns statuses, not per-ref errors.
func (c *Client) Poll(ctx context.Context, raw map[string]string, refs []incident.Ref) ([]incident.RemoteStatus, error) {
	cfg, err := parseConfig(raw)
	if err != nil {
		return nil, err
	}
	var (
		mu       sync.Mutex
		wg       sync.WaitGroup
		out      []incident.RemoteStatus
		firstErr error
		failed   int
	)
	sem := make(chan struct{}, pollConcurrency)
	for _, ref := range refs {
		sem <- struct{}{}
		wg.Add(1)
		go func(ref incident.Ref) { // goroutine lifecycle: joined by wg.Wait below
			defer wg.Done()
			defer func() { <-sem }()
			st, err := c.pollOne(ctx, cfg, ref)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				failed++
				if firstErr == nil || errors.Is(err, incident.ErrNotFound) {
					firstErr = err
				}
				return
			}
			out = append(out, st)
		}(ref)
	}
	wg.Wait()
	if failed > 0 && len(out) == 0 && (len(refs) == 1 || !errors.Is(firstErr, incident.ErrNotFound)) {
		return nil, firstErr
	}
	return out, nil
}

func (c *Client) pollOne(ctx context.Context, cfg smConfig, ref incident.Ref) (incident.RemoteStatus, error) {
	id, err := incidentID(ref)
	if err != nil {
		return incident.RemoteStatus{}, err
	}
	q := url.Values{}
	q.Set("type", "Incident")
	q.Set("system", cfg.ExternalSystem)
	q.Set("layout", "Id,Status,PhaseId,Solution,LastUpdateTime,AssignedToPerson.Name")
	var resp cesGetResponse
	if err := c.call(ctx, cfg, http.MethodGet, "/"+url.PathEscape(id)+"?"+q.Encode(), nil, &resp); err != nil {
		return incident.RemoteStatus{}, fmt.Errorf("comm-opentext-sm: poll %s: %w", id, err)
	}
	if len(resp.Entities) == 0 {
		return incident.RemoteStatus{}, incident.ErrNotFound
	}
	p := resp.Entities[0].Properties
	return incident.RemoteStatus{
		Ref:       c.ref(cfg, id),
		State:     mapRemote(str(p, "Status"), str(p, "PhaseId")),
		Assignee:  truncate(str(p, "AssignedToPerson.Name"), 200),
		Note:      truncate(strings.TrimSpace(tagPattern.ReplaceAllString(str(p, "Solution"), "")), 500),
		UpdatedAt: millis(str(p, "LastUpdateTime"), c.now()),
	}, nil
}
