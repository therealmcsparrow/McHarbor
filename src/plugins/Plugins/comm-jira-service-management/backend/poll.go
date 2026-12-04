// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"

	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/incident"
)

const (
	pollBatch       = 50
	pollConcurrency = 8
)

var issueKeyRe = regexp.MustCompile(`^[A-Z][A-Z0-9_]+-\d+$`)

// Poll reads the current state of every open link: one JQL search per 50 issue keys in request
// mode, one read per alert in alerts mode. A partial result is returned, because the host
// drops the whole batch on a returned error.
func (c *Client) Poll(ctx context.Context, raw map[string]string, refs []incident.Ref) ([]incident.RemoteStatus, error) {
	cfg, err := parseConfig(raw)
	if err != nil {
		return nil, configError(err)
	}
	if cfg.Mode == "alerts" {
		return c.pollAlerts(ctx, cfg, refs)
	}
	return c.pollRequests(ctx, cfg, refs)
}

func (c *Client) pollRequests(ctx context.Context, cfg jsmConfig, refs []incident.Ref) ([]incident.RemoteStatus, error) {
	var keys []string
	for _, r := range refs {
		// A key reaches JQL only after it matches the Jira key grammar, so nothing else is interpolated.
		if issueKeyRe.MatchString(r.Number) {
			keys = append(keys, r.Number)
		}
	}
	var out []incident.RemoteStatus
	for start := 0; start < len(keys); start += pollBatch {
		batch := keys[start:min(start+pollBatch, len(keys))]
		quoted := make([]string, len(batch))
		for i, k := range batch {
			quoted[i] = jqlQuote(k)
		}
		issues, err := c.searchIssues(ctx, cfg, "key in ("+strings.Join(quoted, ",")+")", pollBatch)
		if err != nil {
			if len(out) > 0 {
				return out, nil
			}
			return nil, err
		}
		seen := map[string]bool{}
		for _, i := range issues {
			seen[i.Key] = true
			out = append(out, issueStatus(cfg, i, c.now()))
		}
		for _, k := range batch {
			if !seen[k] {
				out = append(out, incident.RemoteStatus{Ref: incident.Ref{Number: k, URL: cfg.Site + "/browse/" + k}, State: incident.RemoteCancelled, Note: "not found in Jira", UpdatedAt: c.now().UTC()})
			}
		}
	}
	return out, nil
}

func (c *Client) pollAlerts(ctx context.Context, cfg jsmConfig, refs []incident.Ref) ([]incident.RemoteStatus, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	type result struct {
		st  incident.RemoteStatus
		ok  bool
		err error
	}
	results := make([]result, len(refs))
	sem := make(chan struct{}, pollConcurrency)
	var wg sync.WaitGroup
	for i, ref := range refs {
		wg.Add(1)
		go func(i int, ref incident.Ref) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				results[i].err = ctx.Err()
				return
			}
			defer func() { <-sem }()
			id, err := c.alertID(ctx, cfg, ref)
			if err == nil && id == "" {
				err = fmt.Errorf("%w: empty alert id", incident.ErrNotFound)
			}
			var out struct {
				Data opsAlert `json:"data"`
			}
			if err == nil {
				err = c.do(ctx, cfg, http.MethodGet, c.opsURL(cfg, "/"+url.PathEscape(id)), nil, &out)
			}
			switch {
			case errors.Is(err, incident.ErrNotFound):
				return
			case err != nil:
				results[i].err = err
				return
			}
			if out.Data.ID == "" && out.Data.AlertID == "" {
				out.Data.ID = id
			}
			results[i] = result{st: alertStatus(out.Data, c.now()), ok: true}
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
	return out, nil
}
