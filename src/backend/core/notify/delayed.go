// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package notify

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/encryption"
)

// maxDelayed bounds what a sealed node keeps in memory; past it the oldest notification is dropped.
const maxDelayed = 500

type delayedSend struct {
	d   *Dispatcher
	req ChannelRequest
	at  time.Time
}

// DelayedQueue holds background notifications a sealed node could not send, because the channel's
// credentials are sealed. It lives in memory only, so a restart loses it.
type DelayedQueue struct {
	mu      sync.Mutex
	items   []delayedSend
	dropped int
}

// Delayed is this process's queue; the platform flushes it after an unseal.
var Delayed = &DelayedQueue{}

func (q *DelayedQueue) add(d *Dispatcher, req ChannelRequest) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.items) >= maxDelayed {
		q.items = q.items[1:]
		q.dropped++
	}
	q.items = append(q.items, delayedSend{d: d, req: req, at: time.Now().UTC()})
}

// Len returns how many notifications wait and how many were dropped since the last flush.
func (q *DelayedQueue) Len() (waiting, dropped int) {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.items), q.dropped
}

// Flush sends everything that waited, oldest first, each marked with when it was meant to go out. A
// send that fails is logged; one that finds the vault sealed again goes back into the queue.
func (q *DelayedQueue) Flush(ctx context.Context) {
	q.mu.Lock()
	items, dropped := q.items, q.dropped
	q.items, q.dropped = nil, 0
	q.mu.Unlock()
	if dropped > 0 {
		slog.Warn("notifications were dropped while McHarbor was sealed", "dropped", dropped, "limit", maxDelayed)
	}
	// bounded by maxDelayed
	for _, it := range items {
		if ctx.Err() != nil {
			return
		}
		req := it.req
		req.Message += "\n\n(Delayed by the vault seal; raised at " + it.at.Format(time.RFC3339) + ".)"
		_, err := it.d.send(ctx, req)
		if errors.Is(err, encryption.ErrVaultSealed) {
			q.add(it.d, it.req)
			continue
		}
		if err != nil {
			slog.Error("sending a notification delayed by the vault seal failed", "channel", req.ChannelID, "error", err)
		}
	}
}
