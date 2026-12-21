// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package scans

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	coredemo "github.com/therealmcsparrow/mcharbor/core/demo"
	"github.com/therealmcsparrow/mcharbor/core/notify"
	"github.com/therealmcsparrow/mcharbor/core/redact"
)

// digestRunTimeout bounds one digest run, reading findings and reaching every channel.
const digestRunTimeout = 5 * time.Minute

// digestSender is the part of *notify.Dispatcher a digest run sends through.
type digestSender interface {
	SendChannel(ctx context.Context, req notify.ChannelRequest) (*notify.Delivery, error)
}

// digestAudit is the part of *audit.Logger a scheduled run writes to.
type digestAudit interface {
	RecordContext(ctx context.Context, userID, username string, e audit.Entry) error
}

// DigestRunner sends the scan digests that are due, once a minute, from the leader node.
type DigestRunner struct {
	store  *DigestStore
	svc    *Service
	sender digestSender
	audit  digestAudit
	leader func(ctx context.Context) bool
	logger *slog.Logger
	now    func() time.Time

	mu      sync.Mutex
	running map[string]bool
	wg      sync.WaitGroup
}

// NewDigestRunner builds a runner; recorder and leader may be nil.
func NewDigestRunner(store *DigestStore, svc *Service, sender digestSender, recorder digestAudit, leader func(ctx context.Context) bool, logger *slog.Logger) *DigestRunner {
	if logger == nil {
		logger = slog.Default()
	}
	return &DigestRunner{
		store: store, svc: svc, sender: sender, audit: recorder, leader: leader, logger: logger,
		now: func() time.Time { return time.Now().UTC() }, running: map[string]bool{},
	}
}

// Start ticks once a minute until ctx ends.
func (r *DigestRunner) Start(ctx context.Context) {
	r.wg.Add(1)
	go func() { // goroutine lifecycle: exits when ctx (the module's lifetime context) is cancelled
		defer r.wg.Done()
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				r.Tick(ctx)
			}
		}
	}()
}

// Wait blocks until the loop and every run it started have finished.
func (r *DigestRunner) Wait() { r.wg.Wait() }

// Tick starts every due digest, never in demo mode (nothing there may reach a real channel)
// and never on a follower node.
func (r *DigestRunner) Tick(ctx context.Context) {
	if coredemo.Active() || (r.leader != nil && !r.leader(ctx)) {
		return
	}
	now := r.now()
	due, err := r.store.due(ctx, now)
	if err != nil {
		r.logger.Warn("scan digest: listing due digests failed", "error", err)
		return
	}
	for _, d := range due {
		claimed, err := r.store.claim(ctx, d, now)
		if err != nil {
			r.logger.Warn("scan digest: claiming a run failed", "digest", d.ID, "error", err)
			continue
		}
		if !claimed {
			continue
		}
		r.mu.Lock()
		busy := r.running[d.ID]
		r.running[d.ID] = true
		r.mu.Unlock()
		if busy {
			continue
		}
		r.wg.Add(1)
		go func() { // goroutine lifecycle: bounded by digestRunTimeout and the module context; Wait joins it
			defer r.wg.Done()
			defer func() {
				r.mu.Lock()
				delete(r.running, d.ID)
				r.mu.Unlock()
			}()
			r.run(ctx, d)
		}()
	}
}

// run builds one digest, sends it to every channel and records and audits what happened.
func (r *DigestRunner) run(ctx context.Context, d Digest) {
	runCtx, cancel := context.WithTimeout(ctx, digestRunTimeout)
	defer cancel()
	started := r.now()
	var result DigestResult

	content, err := r.svc.BuildDigest(runCtx, d, DigestSince(d))
	switch {
	case err != nil:
		r.logger.Warn("scan digest: building failed", "digest", d.ID, "error", err)
		result.Error = redact.ErrorDetail(err.Error())
	case content.Empty() && !d.SendWhenEmpty:
		result = DigestResult{Vulnerabilities: content.TotalCount, New: content.NewCount, Skipped: skippedEmpty}
	default:
		result = r.deliver(runCtx, d, content)
	}

	bg := context.WithoutCancel(ctx)
	if err := r.store.record(bg, d.ID, started, result); err != nil {
		r.logger.Warn("scan digest: recording the result failed", "digest", d.ID, "error", err)
	}
	if r.audit == nil {
		return
	}
	severity := "info"
	if result.Error != "" || len(result.Failed) > 0 {
		severity = "warning"
	}
	if err := r.audit.RecordContext(bg, "system", "system", audit.Entry{
		Action: "scans.digest_sent", Severity: severity, EntityType: "scan_digest", EntityID: d.ID, EntityName: d.Name,
		Details: fmt.Sprintf("reached %d channels, %d failed, %d findings, %d new", result.Sent, len(result.Failed), result.Vulnerabilities, result.New),
	}); err != nil {
		r.logger.Warn("scan digest: audit failed", "digest", d.ID, "error", err)
	}
}

// deliver sends content to each of the digest's channels; one failing channel never stops the rest.
func (r *DigestRunner) deliver(ctx context.Context, d Digest, content DigestContent) DigestResult {
	result := DigestResult{Vulnerabilities: content.TotalCount, New: content.NewCount}
	types := r.channelTypes(ctx)
	type rendered struct{ title, body string }
	byLimit := map[int]rendered{}
	for _, channel := range d.Channels {
		limit := digestBodyLimit(types[channel])
		msg, ok := byLimit[limit]
		if !ok {
			msg.title, msg.body = RenderDigestFor(content, limit)
			byLimit[limit] = msg
		}
		if _, err := r.sender.SendChannel(ctx, notify.ChannelRequest{ChannelID: channel, Title: msg.title, Message: msg.body}); err != nil {
			r.logger.Warn("scan digest: sending failed", "digest", d.ID, "channel", channel, "error", err)
			result.Failed = append(result.Failed, channel+": "+redact.ErrorDetail(err.Error()))
			continue
		}
		result.Sent++
	}
	return result
}

// channelTypes maps each enabled channel id to its type, so each message is cut to what that type
// accepts. A lookup that fails leaves every channel on the default cap rather than stopping the send.
func (r *DigestRunner) channelTypes(ctx context.Context) map[string]string {
	channels, err := r.store.Channels(ctx)
	if err != nil {
		r.logger.Warn("scan digest: reading channel types failed, using the default message cap", "error", err)
		return nil
	}
	types := make(map[string]string, len(channels))
	for _, c := range channels {
		types[c.ID] = c.Type
	}
	return types
}
