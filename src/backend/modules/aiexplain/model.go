// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package aiexplain answers "what is wrong with this object?" for one failing object: it gathers
// bounded, redacted evidence, asks the default AI connection for a cited root cause, and offers
// fixes only from a closed list of permission-gated actions.
package aiexplain

import (
	"context"

	explainc "github.com/therealmcsparrow/mcharbor/core/contracts/explain"
)

// KindContainer is the only subject kind Explain supports today.
const KindContainer = explainc.KindContainer

// ErrSubjectNotFound is returned by an EvidenceSource when the object does not exist.
var ErrSubjectNotFound = explainc.ErrSubjectNotFound

// ErrUnsupportedKind is returned for a subject kind with no evidence source.
var ErrUnsupportedKind = explainc.ErrUnsupportedKind

// Request names the object to explain. EnvID comes from ?env=, never the body, so the route's
// permission scope and the evidence read always agree.
type Request struct {
	Kind  string `json:"kind"`
	ID    string `json:"id"`
	Error string `json:"error,omitempty"`
	EnvID string `json:"-"`
}

// EvidenceItem is one cited block of evidence; ID is what the model cites.
type EvidenceItem = explainc.EvidenceItem

// Bundle is the evidence for one object, before redaction.
type Bundle = explainc.Bundle

// Suggestion is a fix the user may trigger through the normal gated route for Permission.
type Suggestion struct {
	Action     string `json:"action"`
	Label      string `json:"label"`
	Permission string `json:"permission"`
}

// Result is the explanation returned to the client.
type Result struct {
	Summary     string         `json:"summary"`
	Evidence    []EvidenceItem `json:"evidence"`
	Suggestions []Suggestion   `json:"suggestions"`
	IncidentID  string         `json:"incidentId,omitempty"`
}

// EvidenceSource gathers evidence for one subject. The incidents module implements it
// through the explain contract, so this module never imports the modules that own the data.
type EvidenceSource = explainc.EvidenceSource

// Model is the default AI connection: Available reports whether one is configured and loaded.
type Model interface {
	Available(ctx context.Context) bool
	Complete(ctx context.Context, system, prompt string, maxTokens int) (string, error)
}

// StatusResult is the body of GET /ai/explain/status.
type StatusResult struct {
	Available bool `json:"available"`
}
