// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package agent

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/rs/xid"

	"github.com/therealmcsparrow/mcharbor/core/telemetry"
)

// ErrTokenRotateUnsupported means the connected agent did not offer to store a new token: it is older than
// that feature, or its host cannot keep one.
var ErrTokenRotateUnsupported = errors.New("the agent cannot rotate its token")

// RotateToken sends the agent a new token to store and returns its answer. Once this was sent, an error
// does not mean the agent kept the old token, so the caller must go on accepting both.
func (t *AgentTransport) RotateToken(ctx context.Context, token string) (r0 *TokenRotatePayload, err error) {
	observe := telemetry.AgentRPC(t.conn.EnvID, "token_rotate")
	defer func() { observe(err) }()
	if !slices.Contains(t.conn.Capabilities, CapabilityTokenRotate) {
		return nil, ErrTokenRotateUnsupported
	}
	reqID, ch := xid.New().String(), make(chan *WSMessage, 1)
	t.mu.Lock()
	t.tokenRotateWaiters[reqID] = ch
	t.mu.Unlock()
	defer func() {
		t.mu.Lock()
		delete(t.tokenRotateWaiters, reqID)
		t.mu.Unlock()
	}()
	if err := t.conn.WriteJSON(WSMessage{Type: MsgTokenRotateRequest, ID: reqID, TokenRotate: &TokenRotatePayload{Token: token}}); err != nil {
		return nil, fmt.Errorf("sending the new token to the agent: %w", err)
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case msg := <-ch:
		return msg.TokenRotate, nil
	case <-t.done:
		return nil, errors.New("agent transport closed")
	}
}

// deliverTokenRotate hands the agent's answer to the waiting RotateToken; it runs in the read loop, so it
// never blocks.
func (t *AgentTransport) deliverTokenRotate(msg *WSMessage) {
	if msg.TokenRotate == nil {
		return
	}
	t.mu.Lock()
	ch := t.tokenRotateWaiters[msg.ID]
	t.mu.Unlock()
	if ch == nil {
		return
	}
	select {
	case ch <- msg:
	default:
		t.logger.Warn("agent token rotation answer dropped", "id", msg.ID)
	}
}
