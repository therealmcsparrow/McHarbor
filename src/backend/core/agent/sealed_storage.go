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

// ErrSealedStorageUnsupported is returned without sending when the agent did not advertise
// SealedStorageCapability: an older agent would drop the request and leave the caller waiting.
var ErrSealedStorageUnsupported = errors.New("agent does not serve sealed storage")

// SealedStorageSupported reports whether the agent advertised SealedStorageCapability at
// handshake; a relayed connection carries no capabilities and reads as unsupported.
func (t *AgentTransport) SealedStorageSupported() bool {
	return slices.Contains(t.conn.Capabilities, SealedStorageCapability)
}

// SealedStorageSetup asks the native agent to run its embedded setup script for root and size.
// A refusal the agent made on purpose comes back in the payload; err is transport failure only.
func (t *AgentTransport) SealedStorageSetup(ctx context.Context, root string, sizeBytes int64) (*SealedStoragePayload, error) {
	return t.sealedStorage(ctx, MsgSealedStorageSetup, SealedStoragePayload{Root: root, SizeBytes: sizeBytes})
}

// SealedStorageStatus asks the native agent what the host reports about the sealed root.
func (t *AgentTransport) SealedStorageStatus(ctx context.Context, root string) (*SealedStoragePayload, error) {
	return t.sealedStorage(ctx, MsgSealedStorageStatus, SealedStoragePayload{Root: root})
}

func (t *AgentTransport) sealedStorage(ctx context.Context, msgType string, payload SealedStoragePayload) (r0 *SealedStoragePayload, err error) {
	observe := telemetry.AgentRPC(t.conn.EnvID, msgType)
	defer func() { observe(err) }()
	if !t.SealedStorageSupported() {
		return nil, ErrSealedStorageUnsupported
	}
	reqID := xid.New().String()
	ch := make(chan *WSMessage, 1)
	t.mu.Lock()
	t.sealedStorageWaiters[reqID] = ch
	t.mu.Unlock()
	defer func() {
		t.mu.Lock()
		delete(t.sealedStorageWaiters, reqID)
		t.mu.Unlock()
	}()
	if err := t.conn.WriteJSON(WSMessage{Type: msgType, ID: reqID, SealedStorage: &payload}); err != nil {
		return nil, fmt.Errorf("sending %s to agent: %w", msgType, err)
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case msg := <-ch:
		return msg.SealedStorage, nil
	case <-t.done:
		return nil, errors.New("agent transport closed")
	}
}
