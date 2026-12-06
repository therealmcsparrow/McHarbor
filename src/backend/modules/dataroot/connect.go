// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package dataroot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/therealmcsparrow/mcharbor/core/contracts/agentws"
	"github.com/therealmcsparrow/mcharbor/core/hooks"
)

// maxPlatformBytes bounds the hello's platform; every value the agent sends is a short token.
const maxPlatformBytes = 32

// boundedHello returns the hello's suggestion and platform as they may be stored and shown:
// a suggestion that is not a printable absolute path within maxPathBytes, or a platform that
// is not printable within maxPlatformBytes, is dropped to "" rather than stored as sent.
func boundedHello(h Hello) (suggested, platform string) {
	if h.Suggested != "" && printable(h.Suggested) && checkSyntax(h.Suggested) == nil {
		suggested = h.Suggested
	}
	if len(h.Platform) <= maxPlatformBytes && printable(h.Platform) {
		platform = h.Platform
	}
	return suggested, platform
}

// printable reports whether s is valid UTF-8 made only of printable runes; spaces are allowed,
// since a NAS share name may carry one.
func printable(s string) bool {
	return utf8.ValidString(s) && strings.IndexFunc(s, func(r rune) bool { return !unicode.IsPrint(r) }) < 0
}

// connectTimeout bounds the work done for one connecting agent, the config push included.
const connectTimeout = 45 * time.Second

// Connector answers agent.connected: it records the agent's suggestion and re-sends the stored
// root when the agent does not already apply it, so a restarted or replaced agent is whole again.
type Connector struct {
	svc      *Service
	stop     chan struct{}
	stopOnce sync.Once
	wg       sync.WaitGroup
}

// NewConnector returns a Connector whose pushes end when Stop is called.
func NewConnector(svc *Service) *Connector {
	return &Connector{svc: svc, stop: make(chan struct{})}
}

// Subscribe attaches the connector to bus; the push runs off the bus worker, because it waits
// for the agent's reply and would otherwise hold up every other event.
func (c *Connector) Subscribe(bus *hooks.Bus) error {
	_, err := hooks.Subscribe(bus, agentws.ConnectedEvent, func(ctx context.Context, ev agentws.Connected) {
		if _, remote := hooks.RemoteOrigin(ctx); remote {
			return // another node holds this connection and handles it
		}
		c.wg.Add(1)
		// goroutine lifecycle: ends when Connected returns, at the latest after connectTimeout or Stop.
		go func() {
			defer c.wg.Done()
			ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), connectTimeout)
			defer cancel()
			go func() { // goroutine lifecycle: ends when the push finishes (ctx done) or Stop closes stop.
				select {
				case <-c.stop:
					cancel()
				case <-ctx.Done():
				}
			}()
			if err := c.Connected(ctx, ev); err != nil {
				c.svc.logger.Warn("dataroot: handling a connected agent failed", "env", ev.EnvID, "error", err)
			}
		}()
	})
	if err != nil {
		return fmt.Errorf("subscribing to %s: %w", agentws.ConnectedEvent.Name(), err)
	}
	return nil
}

// Stop cancels running pushes and waits for them.
func (c *Connector) Stop() {
	c.stopOnce.Do(func() { close(c.stop) })
	c.wg.Wait()
}

// Connected stores the hello's suggestion and pushes config when the stored root differs from
// what the agent applies. A stored empty root is pushed only when a root was applied before, so
// clearing reaches an agent that was offline while an agent-env fallback is left alone.
func (c *Connector) Connected(ctx context.Context, ev agentws.Connected) error {
	s := c.svc
	var hello Hello
	if len(ev.DataRootHello) > 0 {
		if err := json.Unmarshal(ev.DataRootHello, &hello); err != nil {
			return fmt.Errorf("decoding the data-root hello of %s: %w", ev.EnvID, err)
		}
		suggested, platform := boundedHello(hello)
		if err := s.store.SetSuggestion(ctx, ev.EnvID, suggested, platform); err != nil {
			return err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	row, err := s.store.Get(ctx, ev.EnvID)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	switch {
	case row.DataRoot == hello.Active:
		return s.store.SetApplied(ctx, ev.EnvID, hello.Active, "")
	case row.DataRoot == "" && row.AppliedRoot == "":
		return nil
	}
	run, e, err := s.runner(ctx, ev.EnvID)
	if err != nil {
		var refusal *Refusal
		if errors.As(err, &refusal) {
			return s.store.SetApplied(ctx, ev.EnvID, "", string(refusal.Code))
		}
		return err
	}
	s.apply(ctx, ev.EnvID, e, run, row.DataRoot, row.GraceHours)
	return nil
}
