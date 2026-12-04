// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/incident"
)

const (
	pollConcurrency = 4
	lowBudget       = 10
)

// Poll reads each ticket with at most pollConcurrency calls in flight and stops launching new
// ones when the account's shared rate budget runs low, returning what it has: the host drops a
// whole batch on a returned error, and every integration on the account draws on the same limit.
func (c *Client) Poll(ctx context.Context, raw map[string]string, refs []incident.Ref) ([]incident.RemoteStatus, error) {
	cfg, err := parseConfig(raw)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	type result struct {
		st  incident.RemoteStatus
		ok  bool
		err error
	}
	results := make([]result, len(refs))
	names := &agentNames{c: c, cfg: cfg, byID: map[int64]string{}}
	var low atomic.Bool
	sem := make(chan struct{}, pollConcurrency)
	var wg sync.WaitGroup
	for i, ref := range refs {
		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
		}
		if ctx.Err() != nil || low.Load() {
			break
		}
		wg.Add(1)
		go func(i int, ref incident.Ref) {
			defer wg.Done()
			defer func() { <-sem }()
			id, err := ticketID(ref)
			if err != nil {
				results[i].err = err
				return
			}
			var out struct {
				Ticket fsTicket `json:"ticket"`
			}
			remaining := -1
			err = c.doRate(ctx, cfg, http.MethodGet, "/api/v2/tickets/"+strconv.Itoa(id), nil, &out, &remaining)
			if remaining >= 0 && remaining < lowBudget {
				low.Store(true)
			}
			switch {
			case errors.Is(err, incident.ErrNotFound):
				results[i] = result{ok: true, st: incident.RemoteStatus{
					Ref: c.ref(cfg, id), State: incident.RemoteCancelled, Note: "deleted in Freshservice", UpdatedAt: c.now().UTC(),
				}}
				return
			case err != nil:
				results[i].err = err
				return
			}
			st := incident.RemoteStatus{Ref: c.ref(cfg, id), State: mapStatus(cfg, out.Ticket.Status)}
			if ts, perr := time.Parse(time.RFC3339, out.Ticket.UpdatedAt); perr == nil {
				st.UpdatedAt = ts
			}
			if out.Ticket.ResponderID != nil {
				st.Assignee = names.name(ctx, *out.Ticket.ResponderID)
			}
			results[i] = result{st: st, ok: true}
		}(i, ref)
	}
	wg.Wait()
	var out []incident.RemoteStatus
	var firstErr error
	failed := 0
	for _, r := range results {
		switch {
		case r.ok:
			out = append(out, r.st)
		case r.err != nil:
			failed++
			if firstErr == nil {
				firstErr = r.err
			}
		}
	}
	if failed > 0 && len(out) == 0 {
		return nil, firstErr
	}
	return out, nil
}

// agentNames resolves a responder id to a display name once per Poll call; a failed lookup leaves
// the assignee empty rather than failing the ticket's status.
type agentNames struct {
	c    *Client
	cfg  fsConfig
	mu   sync.Mutex
	byID map[int64]string
}

func (a *agentNames) name(ctx context.Context, id int64) string {
	a.mu.Lock()
	if n, ok := a.byID[id]; ok {
		a.mu.Unlock()
		return n
	}
	a.mu.Unlock()
	var out struct {
		Agent struct {
			First string `json:"first_name"`
			Last  string `json:"last_name"`
		} `json:"agent"`
	}
	n := ""
	if err := a.c.do(ctx, a.cfg, http.MethodGet, "/api/v2/agents/"+strconv.FormatInt(id, 10), nil, &out); err == nil {
		n = strings.TrimSpace(out.Agent.First + " " + out.Agent.Last)
	}
	a.mu.Lock()
	a.byID[id] = n
	a.mu.Unlock()
	return n
}
