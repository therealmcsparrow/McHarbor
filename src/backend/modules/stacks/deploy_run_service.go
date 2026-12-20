// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"context"
	"fmt"
	"time"
)

// DeployOutputChunk is one read of a deploy's live output: the bytes from Offset to Next,
// whether bytes before Offset were already dropped, and the deploy's state.
type DeployOutputChunk struct {
	Offset    int64          `json:"offset"`
	Next      int64          `json:"next"`
	Data      string         `json:"data"`
	Truncated bool           `json:"truncated"`
	Done      bool           `json:"done"`
	State     DeployRunState `json:"state"`
}

// deployRunOf returns the run of the stack's deploy id that this server holds, nil when it holds
// none, and an error only when the stack could not be read. A deploy of another stack is none.
func (s *Service) deployRunOf(ctx context.Context, name, deployID string) (*Stack, *deployRun, error) {
	st, err := s.byName(ctx, name)
	if err != nil {
		return nil, nil, fmt.Errorf("reading stack %s: %w", name, err)
	}
	if st == nil {
		return nil, nil, nil
	}
	run := s.hub.lookupRun(deployID)
	if run == nil || run.StackID != st.ID {
		return st, nil, nil
	}
	return st, run, nil
}

// DeployOutput reads the stack's deploy output from offset from. found is false for an unknown
// stack; chunk is nil when this server holds no output for the deploy.
func (s *Service) DeployOutput(ctx context.Context, name, deployID string, from int64) (chunk *DeployOutputChunk, found bool, err error) {
	st, run, err := s.deployRunOf(ctx, name, deployID)
	if err != nil || st == nil {
		return nil, false, err
	}
	if run == nil {
		return nil, true, nil
	}
	return run.chunk(from), true, nil
}

func (r *deployRun) chunk(from int64) *DeployOutputChunk {
	sl := r.out.read(from)
	return &DeployOutputChunk{Offset: sl.Offset, Next: sl.Next, Data: string(sl.Data), Truncated: sl.Truncated, Done: sl.Done, State: r.state()}
}

// CancelDeploy stops the stack's running deploy id on behalf of actor. found is false for an
// unknown stack; ErrDeployNotRunning is returned for a deploy this server is not running.
func (s *Service) CancelDeploy(ctx context.Context, name, deployID, actor string) (state *DeployRunState, found bool, err error) {
	st, run, err := s.deployRunOf(ctx, name, deployID)
	if err != nil || st == nil {
		return nil, false, err
	}
	if run == nil || !run.requestCancel(actor) {
		return nil, true, ErrDeployNotRunning
	}
	out := run.state()
	return &out, true, nil
}

// deployStreamIdle is how often a follower with nothing new hears from the stream, which keeps
// proxies from closing it.
const deployStreamIdle = 15 * time.Second

// StreamDeployOutput follows the stack's deploy output from offset from until the deploy has
// ended and every byte was emitted, ctx ends, or emit fails. idle runs when nothing was written
// for deployStreamIdle. found is false for an unknown stack; held is false when this server holds
// no output for the deploy, and then nothing was emitted.
func (s *Service) StreamDeployOutput(ctx context.Context, name, deployID string, from int64, emit func(DeployOutputChunk) error, idle func() error) (found, held bool, err error) {
	st, run, err := s.deployRunOf(ctx, name, deployID)
	if err != nil || st == nil {
		return false, false, err
	}
	if run == nil {
		return true, false, nil
	}
	first := true
	timer := time.NewTimer(deployStreamIdle)
	defer timer.Stop()
	for {
		sl := run.out.read(from)
		if first || len(sl.Data) > 0 || sl.Truncated || sl.Done {
			c := DeployOutputChunk{Offset: sl.Offset, Next: sl.Next, Data: string(sl.Data), Truncated: sl.Truncated, Done: sl.Done, State: run.state()}
			if err := emit(c); err != nil {
				return true, true, err
			}
			first = false
			timer.Reset(deployStreamIdle)
		}
		if sl.Done {
			return true, true, nil
		}
		from = sl.Next
		if len(sl.Data) > 0 {
			continue // more may be buffered past this chunk
		}
		select {
		case <-ctx.Done():
			return true, true, nil
		case <-sl.Wake:
		case <-timer.C:
			if err := idle(); err != nil {
				return true, true, err
			}
			timer.Reset(deployStreamIdle)
		}
	}
}
