// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"sync"
	"time"
)

// balanceTickInterval is how often automatic groups are checked for an open window.
const balanceTickInterval = time.Minute

// balanceScheduler runs automatic balancing groups when their window opens. One goroutine with
// an explicit stop, like the snapshot scheduler beside it.
type balanceScheduler struct {
	svc    *Service
	logger pluginLogger
	stop   chan struct{}
	done   chan struct{}
	once   sync.Once
}

func newBalanceScheduler(svc *Service, logger pluginLogger) *balanceScheduler {
	return &balanceScheduler{svc: svc, logger: logger, stop: make(chan struct{}), done: make(chan struct{})}
}

// Start runs the loop until Stop is called.
func (b *balanceScheduler) Start() {
	// goroutine lifecycle: ends when stop is closed by Stop.
	go func() {
		defer close(b.done)
		ticker := time.NewTicker(balanceTickInterval)
		defer ticker.Stop()
		for {
			select {
			case <-b.stop:
				return
			case <-ticker.C:
				b.sweep()
			}
		}
	}()
}

// Stop ends the loop and waits briefly for the current sweep.
func (b *balanceScheduler) Stop() {
	b.once.Do(func() { close(b.stop) })
	select {
	case <-b.done:
	case <-time.After(30 * time.Second):
		b.logger.Warn("kvm: the balancing scheduler did not stop in time")
	}
}

func (b *balanceScheduler) sweep() {
	ctx, cancel := context.WithTimeout(context.Background(), balRunBudget)
	defer cancel()
	due, err := b.svc.dueBalanceGroups(ctx, time.Now().UTC())
	if err != nil {
		b.logger.Error("kvm: reading due balancing groups failed", "error", err)
		return
	}
	for _, g := range due {
		if err := b.svc.RunAutomatic(ctx, g); err != nil {
			b.logger.Warn("kvm: an automatic balancing run failed", "group", g.ID, "error", err)
		}
		select {
		case <-b.stop:
			return
		default:
		}
	}
}
