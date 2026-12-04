// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package module

import (
	"context"
	"errors"
	"fmt"
)

// ErrNilJob is returned at mount when a job module's key carries no job.
var ErrNilJob = errors.New("job key carries no job")

// Job is background work a module owns. The host starts it after every module has
// mounted and stops it in reverse, before the platform closes the pools it reads.
type Job interface {
	Start(ctx context.Context) error
	Stop(ctx context.Context) error
}

// JobFuncs adapts two functions to Job, for a worker whose own Start and Stop take no
// context or return nothing; a nil function does nothing.
type JobFuncs struct {
	StartFunc func(ctx context.Context) error
	StopFunc  func(ctx context.Context) error
}

// Start runs StartFunc.
func (j JobFuncs) Start(ctx context.Context) error {
	if j.StartFunc == nil {
		return nil
	}
	return j.StartFunc(ctx)
}

// Stop runs StopFunc.
func (j JobFuncs) Stop(ctx context.Context) error {
	if j.StopFunc == nil {
		return nil
	}
	return j.StopFunc(ctx)
}

// RunJob returns a module named name that requires k and starts and stops the job k
// carries with the host, so the package owning the job decides that it runs.
func RunJob(name string, k *Key[Job]) Module {
	return New(name, func(r Registrar) error {
		Require(r, k)
		var job Job
		r.OnMount(func(_ context.Context, s *Scope) error {
			v, err := Get(s, k)
			if err != nil {
				return err
			}
			if v == nil {
				return fmt.Errorf("module %s: %s: %w", name, k.Name(), ErrNilJob)
			}
			job = v
			return nil
		})
		r.OnStart(func(ctx context.Context) error { return job.Start(ctx) })
		r.OnStop(func(ctx context.Context) error { return job.Stop(ctx) })
		return nil
	})
}
