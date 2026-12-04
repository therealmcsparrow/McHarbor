// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package module_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/module"
)

// TestRunJobStartsAfterEveryMountAndStopsInReverse pins the order a moved platform job
// relies on: no job starts before the last module mounted, and jobs stop in reverse.
func TestRunJobStartsAfterEveryMountAndStopsInReverse(t *testing.T) {
	rec := &recorder{}
	keyA := module.NewKey[module.Job]("test.job.a")
	keyB := module.NewKey[module.Job]("test.job.b")
	job := func(name string) module.Job {
		return module.JobFuncs{
			StartFunc: func(context.Context) error { rec.add("start " + name); return nil },
			StopFunc:  func(context.Context) error { rec.add("stop " + name); return nil },
		}
	}
	late := testMod{name: "late", register: func(r module.Registrar) {
		r.OnMount(func(context.Context, *module.Scope) error { rec.add("mount late"); return nil })
	}}
	h := newHost(t, module.RunJob("a", keyA), module.RunJob("b", keyB), late)
	if err := errors.Join(module.Supply(h, keyA, job("a")), module.Supply(h, keyB, job("b"))); err != nil {
		t.Fatal(err)
	}
	if err := h.Boot(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := h.Stop(context.Background()); err != nil {
		t.Fatal(err)
	}
	want := []string{"mount late", "start a", "start b", "stop b", "stop a"}
	if got := rec.list(); !slices.Equal(got, want) {
		t.Fatalf("lifecycle = %v, want %v", got, want)
	}
}

// TestRunJobRefusesAMissingOrNilJob: an unsupplied key is a named plan error, a nil job a
// named mount error, and an empty JobFuncs is a valid job that does nothing.
func TestRunJobRefusesAMissingOrNilJob(t *testing.T) {
	key := module.NewKey[module.Job]("test.job.missing")
	h := newHost(t, module.RunJob("missing", key))
	var missing *module.MissingProviderError
	if _, err := h.Plan(); !errors.As(err, &missing) || missing.Key != key.Name() {
		t.Fatalf("unsupplied job: err = %v, want MissingProviderError for %s", err, key.Name())
	}

	h = newHost(t, module.RunJob("nil", key))
	if err := module.Supply[module.Job](h, key, nil); err != nil {
		t.Fatal(err)
	}
	if err := h.Boot(context.Background()); !errors.Is(err, module.ErrNilJob) {
		t.Fatalf("nil job: err = %v, want ErrNilJob", err)
	}

	h = newHost(t, module.RunJob("empty", key))
	if err := module.Supply[module.Job](h, key, module.JobFuncs{}); err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(h.Boot(context.Background()), h.Stop(context.Background())); err != nil {
		t.Fatalf("empty JobFuncs: %v", err)
	}
}

// TestRunJobStartFailureStopsWhatStarted: a job that fails to start fails the boot by
// module name, and the job that already started is stopped.
func TestRunJobStartFailureStopsWhatStarted(t *testing.T) {
	rec := &recorder{}
	keyOK := module.NewKey[module.Job]("test.job.ok")
	keyBad := module.NewKey[module.Job]("test.job.bad")
	boom := errors.New("boom")
	h := newHost(t, module.RunJob("ok", keyOK), module.RunJob("bad", keyBad))
	if err := errors.Join(
		module.Supply[module.Job](h, keyOK, module.JobFuncs{
			StartFunc: func(context.Context) error { rec.add("start ok"); return nil },
			StopFunc:  func(context.Context) error { rec.add("stop ok"); return nil },
		}),
		module.Supply[module.Job](h, keyBad, module.JobFuncs{StartFunc: func(context.Context) error { return boom }}),
	); err != nil {
		t.Fatal(err)
	}
	if err := h.Boot(context.Background()); !errors.Is(err, boom) {
		t.Fatalf("boot err = %v, want boom", err)
	}
	if got, want := rec.list(), []string{"start ok", "stop ok"}; !slices.Equal(got, want) {
		t.Fatalf("lifecycle = %v, want %v", got, want)
	}
}
