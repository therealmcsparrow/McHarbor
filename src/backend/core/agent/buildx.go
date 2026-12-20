// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package agent

import (
	"context"
	"errors"
	"fmt"

	"github.com/rs/xid"

	"github.com/therealmcsparrow/mcharbor/core/telemetry"
)

// ErrBuildxUnsupported is the refusal for an agent below the buildx gate; the wrapped
// message names the version and build the agent needs.
var ErrBuildxUnsupported = errors.New("agent does not support multi-platform builds")

// ErrBuildxMissing is the refusal for an agent that reported its capabilities and did not
// list buildx, so the build would fail on the agent host anyway.
var ErrBuildxMissing = errors.New("docker buildx is not installed on the agent host")

// ErrBuildxSyntaxUnsupported is the refusal for an agent that runs buildx but predates
// BuildxSyntaxArg, so it would refuse the Railpack frontend argument as reserved.
var ErrBuildxSyntaxUnsupported = errors.New("agent does not accept the Railpack BuildKit frontend")

// buildxOutputBuffer bounds the output frames queued for one run. The agent sends at most
// four a second, so this is a minute of backlog before the read loop starts dropping.
const buildxOutputBuffer = 256

// buildxWaiter is one in-flight run: output frames and the single result travel on
// separate channels so a slow output consumer can never block the result.
type buildxWaiter struct {
	output chan string
	result chan *BuildxPayload
}

// BuildxReady reports whether this agent can run a multi-platform build, so a caller can
// refuse before it stages a context. An unknown capability report (a relayed connection)
// proceeds: the agent itself then answers buildx_missing.
func (t *AgentTransport) BuildxReady() error {
	if t.conn == nil || !clearsBuildFloor(t.conn, BuildxMinVersion, BuildxMinBuild) {
		version, build := "", ""
		if t.conn != nil {
			version, build = t.conn.Version, t.conn.Build
		}
		return fmt.Errorf("%w: requires agent %s build %s or newer, running %s build %s",
			ErrBuildxUnsupported, BuildxMinVersion, BuildxMinBuild, version, build)
	}
	if has, known := t.ReportsCapability(CapabilityBuildx); known && !has {
		return ErrBuildxMissing
	}
	return nil
}

// BuildxSyntaxReady reports whether this agent can run a build that selects the pinned Railpack
// frontend: it must pass BuildxReady and carry the BuildxSyntaxArg exception.
func (t *AgentTransport) BuildxSyntaxReady() error {
	if err := t.BuildxReady(); err != nil {
		return err
	}
	if !clearsBuildFloor(t.conn, BuildxSyntaxMinVersion, BuildxSyntaxMinBuild) {
		return fmt.Errorf("%w: requires agent %s build %s or newer, running %s build %s",
			ErrBuildxSyntaxUnsupported, BuildxSyntaxMinVersion, BuildxSyntaxMinBuild, t.conn.Version, t.conn.Build)
	}
	return nil
}

// RunBuildx runs one multi-platform build on the agent and returns its result. onOutput
// receives every progress frame that arrived before the result, in order. When ctx ends
// the agent is sent buildx_cancel and a result arriving afterwards is dropped.
func (t *AgentTransport) RunBuildx(ctx context.Context, payload BuildxPayload, onOutput func(string)) (r0 *BuildxPayload, err error) {
	envID := ""
	if t.conn != nil {
		envID = t.conn.EnvID
	}
	observe := telemetry.AgentRPC(envID, "buildx")
	defer func() { observe(err) }()
	if err := t.BuildxReady(); err != nil {
		return nil, err
	}
	reqID := xid.New().String()
	w := &buildxWaiter{output: make(chan string, buildxOutputBuffer), result: make(chan *BuildxPayload, 1)}

	// Registered before the write: a fast agent's first output frame would otherwise find
	// no waiter and be dropped, the same ordering rule StreamReader follows.
	t.mu.Lock()
	t.buildxWaiters[reqID] = w
	t.mu.Unlock()
	defer func() {
		t.mu.Lock()
		delete(t.buildxWaiters, reqID)
		t.mu.Unlock()
	}()

	if err := t.conn.WriteJSON(WSMessage{Type: MsgBuildxRun, ID: reqID, Buildx: &payload}); err != nil {
		return nil, fmt.Errorf("sending buildx run to agent: %w", err)
	}

	emit := func(chunk string) {
		if onOutput != nil && chunk != "" {
			onOutput(chunk)
		}
	}
	for {
		select {
		case <-ctx.Done():
			if err := t.conn.WriteJSON(WSMessage{Type: MsgBuildxCancel, ID: reqID}); err != nil {
				t.logger.Debug("agent buildx cancel failed", "id", reqID, "error", err)
			}
			return nil, ctx.Err()
		case chunk := <-w.output:
			emit(chunk)
		case res := <-w.result:
			// The read loop queues output before it delivers the result, so whatever is
			// still buffered here came first and is handed over before returning.
			for drained := false; !drained; {
				select {
				case chunk := <-w.output:
					emit(chunk)
				default:
					drained = true
				}
			}
			if res == nil {
				return nil, errors.New("empty buildx result from agent")
			}
			return res, nil
		case <-t.done:
			return nil, errors.New("agent transport closed")
		}
	}
}

// deliverBuildx hands a buildx_output or buildx_result frame to its waiter without ever
// blocking the read loop; a frame for a run nobody waits on (cancelled) is dropped.
func (t *AgentTransport) deliverBuildx(msg WSMessage) {
	t.mu.Lock()
	w := t.buildxWaiters[msg.ID]
	t.mu.Unlock()
	if w == nil {
		t.logger.Debug("agent buildx frame for no waiter dropped", "type", msg.Type, "id", msg.ID)
		return
	}
	switch msg.Type {
	case MsgBuildxOutput:
		if msg.Buildx == nil {
			return
		}
		select {
		case w.output <- msg.Buildx.Output:
		default:
			t.logger.Warn("agent buildx output dropped", "id", msg.ID)
		}
	case MsgBuildxResult:
		select {
		case w.result <- msg.Buildx:
		default:
			t.logger.Warn("agent buildx result dropped", "id", msg.ID)
		}
	}
}
