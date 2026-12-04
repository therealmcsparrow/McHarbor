// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package explain is the contract Explain gathers evidence through: the incidents
// module assembles it, and the aiexplain module never imports that module.
//
// Layer: platform.
package explain

import (
	"context"
	"errors"

	"github.com/therealmcsparrow/mcharbor/core/module"
)

// KindContainer is the only subject kind Explain supports today.
const KindContainer = "container"

// ErrSubjectNotFound is returned by an EvidenceSource when the object does not exist.
var ErrSubjectNotFound = errors.New("explain subject not found")

// ErrUnsupportedKind is returned for a subject kind with no evidence source.
var ErrUnsupportedKind = errors.New("explain kind not supported")

// EvidenceItem is one citable block of evidence.
type EvidenceItem struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Text  string `json:"text"`
	Cited bool   `json:"cited"`
}

// Bundle is the evidence for one object, before redaction.
type Bundle struct {
	Name       string
	IncidentID string
	Items      []EvidenceItem
}

// EvidenceSource gathers the evidence for one object of kind on envID.
type EvidenceSource interface {
	Gather(ctx context.Context, kind, envID, id string) (*Bundle, error)
}

// Key names the evidence source in a module plan; main.go builds it from the incidents module.
var Key = module.NewKey[EvidenceSource]("explain.evidence")
