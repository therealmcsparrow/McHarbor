// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package dataroot is the contract through which stacks, the App Store and containers learn
// an environment's data root, so none of them imports the module that owns the setting.
//
// Layer: platform.
package dataroot

import (
	"context"

	"github.com/therealmcsparrow/mcharbor/core/module"
)

// DefaultGraceHours is how long an old copy is kept after a move when the operator set no value.
const DefaultGraceHours = 24

// SudoScopeMove is the step-up scope guarding a move; modules/auth lists it in its closed scope set.
const SudoScopeMove = "data_root.move"

// Root is an environment's data root; Set is false when none is configured, which is today's behaviour.
type Root struct {
	Path       string
	Set        bool
	GraceHours int
}

// Allocation asks for the top-level folder <root>/<Name>; Kind separates a stack from a
// container or a plugin-declared workload, and Ref names the owner so a clash can say who holds it.
type Allocation struct {
	Name string
	Kind string
	Ref  string
}

// Resolver answers an environment's data root; every consumer takes it Optional, so a nil
// Resolver (module not linked) means "no root".
type Resolver interface {
	// Root returns the committed root of envID; an unset root is a valid answer, not an error.
	Root(ctx context.Context, envID string) (Root, error)
	// Allocate claims <root>/<a.Name> for one workload and creates it through the agent.
	Allocate(ctx context.Context, envID string, a Allocation) (string, error)
	// Release frees name for a later claim of the same kind and leaves its folder alone; a name
	// that is not live, or is held by another kind, is a no-op, so a caller may release twice.
	Release(ctx context.Context, envID string, kind string, name string) error
}

// Key names the resolver in a module plan; the dataroot module provides it.
var Key = module.NewKey[Resolver]("dataroot.resolver")

// RootOf asks r for envID's root and treats a nil Resolver as an unset root, so a consumer
// needs no nil check of its own when the module is absent.
func RootOf(ctx context.Context, r Resolver, envID string) (Root, error) {
	if r == nil {
		return Root{}, nil
	}
	return r.Root(ctx, envID)
}

// AllocateIn claims a folder under envID's root and reports false, with no error, when no
// root is set or no Resolver is linked, so the caller keeps its legacy path.
func AllocateIn(ctx context.Context, r Resolver, envID string, a Allocation) (string, bool, error) {
	root, err := RootOf(ctx, r, envID)
	if err != nil || !root.Set {
		return "", false, err
	}
	p, err := r.Allocate(ctx, envID, a)
	if err != nil {
		return "", false, err
	}
	return p, true, nil
}

// ReleaseIn releases name through r and treats a nil Resolver as nothing to release, so a
// consumer's failure and removal paths need no nil check of their own.
func ReleaseIn(ctx context.Context, r Resolver, envID, kind, name string) error {
	if r == nil {
		return nil
	}
	return r.Release(ctx, envID, kind, name)
}
