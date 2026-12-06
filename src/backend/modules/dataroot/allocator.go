// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package dataroot

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strings"

	dr "github.com/therealmcsparrow/mcharbor/core/contracts/dataroot"
)

// ErrNoRunner is returned by Allocate until a runner that can create the folder on the host is wired.
var ErrNoRunner = errors.New("no data root runner is wired")

// ErrInvalidName reports an allocation name that is not one plain folder name.
var ErrInvalidName = errors.New("data root folder name is invalid")

// ErrReservedName reports a folder name McHarbor keeps for itself under every root.
var ErrReservedName = errors.New("data root folder name is reserved")

// maxNameBytes bounds a folder name to what every Linux filesystem accepts in one component.
const maxNameBytes = 255

// reservedNames are kept for McHarbor's own use under a root: compute's locations (v3) and
// the probe and journal files the agent writes.
var reservedNames = map[string]bool{"compute": true}

// reservedPrefix is the prefix of every name the agent may create next to the workloads.
const reservedPrefix = ".mcharbor"

// ReservedNameError is a reserved-name refusal. It also matches the contract's ErrNameTaken,
// so a consumer that only knows the contract answers it with the same 409.
type ReservedNameError struct{ Name string }

// Error names the refused folder.
func (e *ReservedNameError) Error() string {
	return fmt.Sprintf("data root folder %q is reserved", e.Name)
}

// Is matches ErrReservedName and the contract's ErrNameTaken.
func (e *ReservedNameError) Is(target error) bool {
	return target == ErrReservedName || target == dr.ErrNameTaken
}

// checkName refuses anything but one plain, non-reserved folder name, so a workload name can
// never climb out of the root or land on a folder McHarbor keeps for itself.
func checkName(name string) error {
	if name == "" || name == "." || name == ".." || len(name) > maxNameBytes || strings.ContainsAny(name, `/\`) {
		return fmt.Errorf("%w: %q", ErrInvalidName, name)
	}
	for _, c := range name {
		if c < 0x20 || c == 0x7f {
			return fmt.Errorf("%w: control character", ErrInvalidName)
		}
	}
	if reservedNames[strings.ToLower(name)] || strings.HasPrefix(strings.ToLower(name), reservedPrefix) {
		return &ReservedNameError{Name: name}
	}
	return nil
}

// mkdirFunc creates <root>/<name> on the environment's host, through the agent or the local runner.
type mkdirFunc func(ctx context.Context, envID, root, name string) error

// resolver answers the contract from the store; mkdir creates the claimed folder through the
// agent or the local runner.
type resolver struct {
	store *Store
	mkdir mkdirFunc
}

// Root returns the committed root of envID, treating a missing row as no root.
func (r *resolver) Root(ctx context.Context, envID string) (dr.Root, error) {
	row, err := r.store.Get(ctx, envID)
	if errors.Is(err, ErrNotFound) {
		return dr.Root{}, nil
	}
	if err != nil {
		return dr.Root{}, err
	}
	return dr.Root{Path: row.DataRoot, Set: row.DataRoot != "", GraceHours: row.GraceHours}, nil
}

// Allocate claims <root>/<a.Name> and creates it through the runner. A live owner, or a released
// folder of another kind, refuses with ErrNameTaken; a released folder of the same kind is
// reused. A claim whose folder cannot be created is released again so the name is not lost.
func (r *resolver) Allocate(ctx context.Context, envID string, a dr.Allocation) (string, error) {
	if err := checkName(a.Name); err != nil {
		return "", err
	}
	root, err := r.Root(ctx, envID)
	if err != nil {
		return "", err
	}
	if !root.Set {
		return "", ErrNotFound
	}
	if r.mkdir == nil {
		return "", ErrNoRunner
	}
	p := path.Join(root.Path, a.Name)
	claim, reused, err := r.store.Claim(ctx, envID, Allocation{Name: a.Name, Kind: a.Kind, Ref: a.Ref, Path: p})
	if err != nil {
		return "", err
	}
	if err := r.mkdir(ctx, envID, root.Path, a.Name); err != nil {
		if !reused {
			if _, relErr := r.store.Release(ctx, envID, claim.Name); relErr != nil {
				return "", errors.Join(err, relErr)
			}
		}
		return "", err
	}
	return p, nil
}

// Release frees name for a later claim of the same kind without touching its folder. Nothing
// live of that kind is not an error, so failure and removal paths may call it unconditionally.
func (r *resolver) Release(ctx context.Context, envID, kind, name string) error {
	_, err := r.store.ReleaseKind(ctx, envID, kind, name)
	return err
}
