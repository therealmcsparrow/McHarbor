// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	cerrdefs "github.com/containerd/errdefs"
	"github.com/moby/moby/client"
)

const (
	wafPollInterval      = 60 * time.Second
	wafPollTimeout       = 50 * time.Second
	wafLeaseTTL          = 3 * wafPollInterval
	wafMaxLinesPerTick   = 5000
	wafFirstReadLookback = 10 * time.Minute
)

// wafLogEngine is the optional engine surface that reads the controller's log since a cursor. It is
// asserted on the engine rather than added to engineAPI so existing engines keep compiling.
type wafLogEngine interface {
	ControllerLogs(ctx context.Context, envID, since string, maxLines int) ([]string, error)
}

var _ wafLogEngine = (*moby)(nil)

// ControllerLogs reads up to maxLines of the controller's stderr and stdout since a timestamp, each
// line prefixed with Docker's own timestamp, through the host pool so agent environments work too.
func (m *moby) ControllerLogs(ctx context.Context, envID, since string, maxLines int) ([]string, error) {
	cli, err := m.client(envID)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, dockerCallTimeout)
	defer cancel()
	rc, err := cli.ContainerLogs(ctx, controllerContainer, client.ContainerLogsOptions{
		ShowStdout: true, ShowStderr: true, Since: since, Timestamps: true,
	})
	if err != nil {
		if cerrdefs.IsNotFound(err) {
			return nil, ErrNoController
		}
		return nil, fmt.Errorf("reading controller logs: %w", err)
	}
	defer closeQuietly(rc)
	return demuxLogLines(rc, maxLines)
}

// PollWAF reads one environment's new firewall events, if this node holds the environment's cursor
// lease, stores them and applies the retention. It returns how many events it read.
func (s *Service) PollWAF(ctx context.Context, envID, node string, at time.Time) (int, error) {
	eng, ok := s.eng.(wafLogEngine)
	if !ok {
		return 0, nil
	}
	c, err := s.st.controller(ctx, envID)
	if err != nil || c == nil || !ImageIsWAF(c.Image) {
		return 0, err
	}
	claimed, err := s.st.claimWAFCursor(ctx, envID, node, at.UTC().Format(wafEventTimeLayout),
		at.Add(wafLeaseTTL).UTC().Format(wafEventTimeLayout))
	if err != nil || !claimed {
		return 0, err
	}
	since, err := s.st.wafCursor(ctx, envID)
	if err != nil {
		return 0, err
	}
	if since == "" {
		since = at.Add(-wafFirstReadLookback).UTC().Format(time.RFC3339Nano)
	}
	lines, err := eng.ControllerLogs(ctx, envID, since, wafMaxLinesPerTick)
	if err != nil {
		return 0, err
	}
	records, last := ParseWAFLog(lines)
	routes, err := s.st.routes(ctx, envID)
	if err != nil {
		return 0, err
	}
	events := assembleWAFEvents(envID, records, routes)
	for _, ev := range events {
		if err := s.st.insertWAFEvent(ctx, ev); err != nil {
			return 0, fmt.Errorf("storing a firewall event: %w", err)
		}
	}
	if last != "" {
		if err := s.st.setWAFCursor(ctx, envID, node, last); err != nil {
			return len(events), fmt.Errorf("advancing the firewall log cursor: %w", err)
		}
	}
	cutoff := at.Add(-wafEventRetention).UTC().Format(wafEventTimeLayout)
	return len(events), s.st.trimWAFEvents(ctx, envID, cutoff, wafEventRetentionRows)
}

// wafPoller runs PollWAF for every environment with a controller once a minute, from Init to Shutdown.
type wafPoller struct {
	svc    *Service
	node   string
	logger pluginLogger
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

func startWAFPoller(svc *Service, logger pluginLogger) *wafPoller {
	ctx, cancel := context.WithCancel(context.Background())
	p := &wafPoller{svc: svc, node: newID(), logger: logger, cancel: cancel}
	p.wg.Add(1)
	go func() {
		defer p.wg.Done()
		t := time.NewTicker(wafPollInterval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				p.tick(ctx)
			}
		}
	}()
	return p
}

func (p *wafPoller) tick(ctx context.Context) {
	envs, err := p.svc.st.controllerEnvs(ctx)
	if err != nil {
		p.warn("ingress: listing controllers for the firewall poll failed", "error", err)
		return
	}
	for _, envID := range envs {
		tctx, cancel := context.WithTimeout(ctx, wafPollTimeout)
		_, err := p.svc.PollWAF(tctx, envID, p.node, time.Now())
		cancel()
		if err != nil && !errors.Is(err, context.Canceled) {
			p.warn("ingress: reading firewall events failed", "env", envID, "error", err)
		}
	}
}

func (p *wafPoller) warn(msg string, args ...any) {
	if p.logger != nil {
		p.logger.Warn(msg, args...)
	}
}

// stop cancels the loop and waits for an in-flight tick to finish.
func (p *wafPoller) stop() {
	if p == nil {
		return
	}
	p.cancel()
	p.wg.Wait()
}
