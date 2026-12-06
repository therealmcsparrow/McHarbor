// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package agent

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/rs/xid"

	"github.com/therealmcsparrow/mcharbor/core/telemetry"
)

// ErrDataRootUnsupported is the refusal for an agent that cannot serve data-root ops: below
// the floor, not Linux, or one that reported its capabilities without data_root.
var ErrDataRootUnsupported = errors.New("agent does not support a data root")

// ErrDataRootBadOp is the refusal for an empty op or the transport's reserved cancel op.
var ErrDataRootBadOp = errors.New("invalid data-root op")

// DataRootDefaultTimeout applies when a caller passes no timeout; the short ops (config,
// validate, mkdir) answer in well under it.
const DataRootDefaultTimeout = 30 * time.Second

// DataRootMaxTimeout caps any caller's timeout, so a lost agent cannot pin a waiter for
// longer than the longest copy a move is allowed to take.
const DataRootMaxTimeout = 12 * time.Hour

// dataRootProgressBuffer bounds the progress frames queued for one request before the read
// loop starts dropping them; progress is advisory, the response is not.
const dataRootProgressBuffer = 256

// DataRootError is the agent's refusal of an op. Code is from the closed set the host maps
// to i18n codes; Message is for the log and the redacted detail, never parsed.
type DataRootError struct {
	Code    string
	Message string
}

// Error makes the refusal readable in a log line without losing the code.
func (e *DataRootError) Error() string {
	if e.Message == "" {
		return "agent data root: " + e.Code
	}
	return "agent data root: " + e.Code + ": " + e.Message
}

// dataRootWaiter is one in-flight op: progress and the single response travel on separate
// channels so a slow progress consumer can never block the response.
type dataRootWaiter struct {
	progress chan []byte
	result   chan *DataRootPayload
}

// dataRootTimeout turns a caller's timeout into the one actually used: the default when
// none is given, never more than DataRootMaxTimeout.
func dataRootTimeout(d time.Duration) time.Duration {
	switch {
	case d <= 0:
		return DataRootDefaultTimeout
	case d > DataRootMaxTimeout:
		return DataRootMaxTimeout
	default:
		return d
	}
}

// DataRootReady reports whether this agent can serve data-root ops, so the host answers
// data_root_unsupported at once instead of waiting out a timeout on a dropped frame. An
// unknown capability report (a relayed connection) proceeds; the agent then refuses itself.
func (t *AgentTransport) DataRootReady() error {
	if t.conn == nil {
		return fmt.Errorf("%w: no agent connection", ErrDataRootUnsupported)
	}
	t.conn.mu.Lock()
	version, build, agentOS := t.conn.Version, t.conn.Build, t.conn.OS
	t.conn.mu.Unlock()
	if !SupportsDataRoot(version, build) {
		return fmt.Errorf("%w: requires agent %s build %s or newer, running %s build %s",
			ErrDataRootUnsupported, DataRootMinVersion, DataRootMinBuild, version, build)
	}
	if agentOS != "" && agentOS != "linux" {
		return fmt.Errorf("%w: agent runs on %s, the data root needs Linux", ErrDataRootUnsupported, agentOS)
	}
	if has, known := t.ReportsCapability(CapabilityDataRoot); known && !has {
		return fmt.Errorf("%w: agent did not report %s", ErrDataRootUnsupported, CapabilityDataRoot)
	}
	return nil
}

// DataRoot runs one data-root op on the agent and returns its response body. onProgress
// receives every progress body that arrived before the response, in order. When ctx ends
// or timeout passes the agent is sent a cancel under the same id and a late response is
// dropped; an agent refusal comes back as a *DataRootError.
func (t *AgentTransport) DataRoot(ctx context.Context, op string, body []byte, timeout time.Duration, onProgress func([]byte)) (out []byte, err error) {
	envID := ""
	if t.conn != nil {
		envID = t.conn.EnvID
	}
	observe := telemetry.AgentRPC(envID, "data_root")
	defer func() { observe(err) }()
	if op == "" || op == DataRootOpCancel {
		return nil, fmt.Errorf("%w: %q", ErrDataRootBadOp, op)
	}
	if err := t.DataRootReady(); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, dataRootTimeout(timeout))
	defer cancel()

	reqID := xid.New().String()
	w := &dataRootWaiter{progress: make(chan []byte, dataRootProgressBuffer), result: make(chan *DataRootPayload, 1)}
	// Registered before the write: a fast agent's first progress frame, or a short op's
	// whole response, would otherwise find no waiter and be dropped (the StreamReader rule).
	t.mu.Lock()
	t.dataRootWaiters[reqID] = w
	t.mu.Unlock()
	defer func() {
		t.mu.Lock()
		delete(t.dataRootWaiters, reqID)
		t.mu.Unlock()
	}()

	if err := t.conn.WriteJSON(WSMessage{Type: MsgDataRootRequest, ID: reqID, DataRoot: &DataRootPayload{Op: op, Body: body}}); err != nil {
		return nil, fmt.Errorf("sending data-root %s to agent: %w", op, err)
	}

	emit := func(p []byte) {
		if onProgress != nil && len(p) > 0 {
			onProgress(p)
		}
	}
	for {
		select {
		case <-ctx.Done():
			if err := t.conn.WriteJSON(WSMessage{Type: MsgDataRootRequest, ID: reqID, DataRoot: &DataRootPayload{Op: DataRootOpCancel}}); err != nil {
				t.logger.Debug("agent data-root cancel failed", "id", reqID, "op", op, "error", err)
			}
			return nil, fmt.Errorf("data-root %s: %w", op, ctx.Err())
		case p := <-w.progress:
			emit(p)
		case res := <-w.result:
			// The read loop queues progress before it delivers the response, so whatever is
			// still buffered came first and is handed over before returning.
			for drained := false; !drained; {
				select {
				case p := <-w.progress:
					emit(p)
				default:
					drained = true
				}
			}
			if res == nil {
				return nil, fmt.Errorf("empty data-root %s response from agent", op)
			}
			if res.ErrorCode != "" {
				return nil, &DataRootError{Code: res.ErrorCode, Message: res.Error}
			}
			return res.Body, nil
		case <-t.done:
			return nil, errors.New("agent transport closed")
		}
	}
}

// deliverDataRoot hands a progress or response frame to its waiter without ever blocking the
// read loop; a frame for a request nobody waits on (cancelled, timed out) is dropped.
func (t *AgentTransport) deliverDataRoot(msg WSMessage) {
	t.mu.Lock()
	w := t.dataRootWaiters[msg.ID]
	t.mu.Unlock()
	if w == nil {
		t.logger.Debug("agent data-root frame for no waiter dropped", "type", msg.Type, "id", msg.ID)
		return
	}
	switch msg.Type {
	case MsgDataRootProgress:
		if msg.DataRoot == nil {
			return
		}
		select {
		case w.progress <- msg.DataRoot.Body:
		default:
			t.logger.Warn("agent data-root progress dropped", "id", msg.ID)
		}
	case MsgDataRootResponse:
		select {
		case w.result <- msg.DataRoot:
		default:
			t.logger.Warn("agent data-root response dropped", "id", msg.ID)
		}
	}
}
