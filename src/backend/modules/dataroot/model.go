// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package dataroot

import (
	"errors"
	"fmt"

	dr "github.com/therealmcsparrow/mcharbor/core/contracts/dataroot"
)

// MaxGraceHours bounds how long an old copy may be kept; the schema CHECK carries the same number.
const MaxGraceHours = 720

// ErrNotFound reports an environment with no data-root row.
var ErrNotFound = errors.New("data root not found")

// ErrInvalidGrace reports a grace period outside 0..MaxGraceHours.
var ErrInvalidGrace = errors.New("grace hours out of range")

// ErrNameTaken reports a top-level folder another workload owns or whose released data
// belongs to another kind of workload; it is the contract's sentinel, so consumers match it.
var ErrNameTaken = dr.ErrNameTaken

// Row is the stored setting of one environment; an empty DataRoot means none is set.
type Row struct {
	ID                string
	EnvironmentID     string
	DataRoot          string
	GraceHours        int
	SuggestedRoot     string
	SuggestedPlatform string
	AppliedRoot       string
	AppliedAt         string
	LastErrorCode     string
	CheckFsType       string
	CheckFreeBytes    int64
	CheckedAt         string
	CreatedAt         string
	UpdatedAt         string
}

// Allocation is one claimed top-level folder under an environment's root; ReleasedAt is empty
// while a live workload owns it.
type Allocation struct {
	ID            string
	EnvironmentID string
	Name          string
	Kind          string
	Ref           string
	Path          string
	ReleasedAt    string
	CreatedAt     string
	UpdatedAt     string
}

// NameTakenError carries the allocation that blocks a claim, so the 409 can name its owner.
type NameTakenError struct {
	Owner Allocation
}

// Error describes the clash without the owner's path.
func (e *NameTakenError) Error() string {
	return fmt.Sprintf("data root name %q is held by %s %q", e.Owner.Name, e.Owner.Kind, e.Owner.Ref)
}

// Is makes a NameTakenError match ErrNameTaken.
func (e *NameTakenError) Is(target error) bool { return target == ErrNameTaken }
