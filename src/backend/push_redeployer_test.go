// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build !no_gitops

package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/modules/stacks"
)

// fakePushStacks stands in for the stacks service and records what the adapter saved.
type fakePushStacks struct {
	self        bool
	compose     string
	env         map[string]string
	deployErr   error
	updateErrAt int // 1-based call of Update that fails; 0 never
	updates     []stacks.UpdateRequest
}

func (f *fakePushStacks) TargetsMcHarbor(context.Context, string, string) (bool, error) {
	return f.self, nil
}

func (f *fakePushStacks) ComposeContent(context.Context, string) (string, error) {
	return f.compose, nil
}

func (f *fakePushStacks) EnvVars(context.Context, string) (map[string]string, error) {
	return f.env, nil
}

func (f *fakePushStacks) Update(_ context.Context, _ string, req stacks.UpdateRequest) (*stacks.Stack, error) {
	f.updates = append(f.updates, req)
	if f.updateErrAt == len(f.updates) {
		return nil, errors.New("disk full")
	}
	if req.Compose != nil {
		f.compose = *req.Compose
	}
	if req.EnvVars != nil {
		f.env = req.EnvVars
	}
	return &stacks.Stack{}, nil
}

func (f *fakePushStacks) RedeployForBuild(context.Context, string, string) error { return f.deployErr }

func newFakePushStacks() *fakePushStacks {
	return &fakePushStacks{compose: "old: compose", env: map[string]string{"A": "1", "S": "${secret:s}"}}
}

func TestPushRedeployerPutsTheOldFilesBackWhenAHookRefuses(t *testing.T) {
	f := newFakePushStacks()
	f.deployErr = &stacks.HookRefusal{Outcome: "failed", WorkflowName: "gate", RunID: "run-1"}
	err := gitopsPushRedeployer{svc: f}.RedeployFromGit(t.Context(), "env-1", "web", "Git push (repo@1234)", "new: compose", map[string]string{"A": "2"}, nil)
	var refusal *stacks.HookRefusal
	if !errors.As(err, &refusal) || !strings.Contains(err.Error(), "the stack is unchanged") {
		t.Fatalf("err = %v, want the hook's refusal, saying the stack is unchanged", err)
	}
	if len(f.updates) != 2 {
		t.Fatalf("%d saves, want the new files and then the old ones", len(f.updates))
	}
	if got := *f.updates[0].Compose; got != "new: compose" {
		t.Fatalf("first save = %q", got)
	}
	if f.compose != "old: compose" || fmt.Sprint(f.env) != fmt.Sprint(map[string]string{"A": "1", "S": "${secret:s}"}) {
		t.Fatalf("after the refusal compose=%q env=%v, want the previous files", f.compose, f.env)
	}
}

func TestPushRedeployerLeavesTheVariablesAloneWhenThePushHadNone(t *testing.T) {
	f := newFakePushStacks()
	f.deployErr = &stacks.HookRefusal{Outcome: "failed"}
	if err := (gitopsPushRedeployer{svc: f}).RedeployFromGit(t.Context(), "env-1", "web", "a", "new: compose", nil, nil); err == nil {
		t.Fatal("a refused deploy reported success")
	}
	for i, u := range f.updates {
		if u.EnvVars != nil {
			t.Fatalf("save %d touched the variables: %v", i, u.EnvVars)
		}
	}
	if f.compose != "old: compose" {
		t.Fatalf("compose = %q, want it restored", f.compose)
	}
}

func TestPushRedeployerSaysSoWhenTheOldFilesCannotBePutBack(t *testing.T) {
	f := newFakePushStacks()
	f.deployErr = &stacks.HookRefusal{Outcome: "failed"}
	f.updateErrAt = 2
	err := gitopsPushRedeployer{svc: f}.RedeployFromGit(t.Context(), "env-1", "web", "a", "new: compose", nil, nil)
	if err == nil || !strings.Contains(err.Error(), "could not be put back") || !strings.Contains(err.Error(), "disk full") {
		t.Fatalf("err = %v, want the restore failure named", err)
	}
}

func TestPushRedeployerKeepsTheNewFilesWhenTheDeployFailsForAnotherReason(t *testing.T) {
	f := newFakePushStacks()
	f.deployErr = errors.New("compose up failed")
	err := gitopsPushRedeployer{svc: f}.RedeployFromGit(t.Context(), "env-1", "web", "a", "new: compose", nil, nil)
	if err == nil || !strings.Contains(err.Error(), "saved but not deployed") {
		t.Fatalf("err = %v, want 'saved but not deployed'", err)
	}
	if len(f.updates) != 1 || f.compose != "new: compose" {
		t.Fatalf("saves=%d compose=%q, want the new file kept", len(f.updates), f.compose)
	}
}

func TestPushRedeployerRefusesAStackThatRunsMcHarborBeforeSavingAnything(t *testing.T) {
	f := newFakePushStacks()
	f.self = true
	err := gitopsPushRedeployer{svc: f}.RedeployFromGit(t.Context(), "env-1", "web", "a", "new: compose", nil, nil)
	if !errors.Is(err, stacks.ErrStackTargetsSelf) {
		t.Fatalf("err = %v, want ErrStackTargetsSelf", err)
	}
	if len(f.updates) != 0 {
		t.Fatalf("saved %d times before refusing", len(f.updates))
	}
}

func TestPushRedeployerSavesOnceOnSuccess(t *testing.T) {
	f := newFakePushStacks()
	if err := (gitopsPushRedeployer{svc: f}).RedeployFromGit(t.Context(), "env-1", "web", "a", "new: compose", map[string]string{"A": "2"}, nil); err != nil {
		t.Fatal(err)
	}
	if len(f.updates) != 1 || f.compose != "new: compose" || f.env["A"] != "2" {
		t.Fatalf("saves=%d compose=%q env=%v", len(f.updates), f.compose, f.env)
	}
}
