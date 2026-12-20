// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package approvals

import (
	"context"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/module"
)

// StepUpParker parks a route call that needs a step-up window its caller cannot hold (an API key) as
// an approval, and lets the route accept the one replay of that approval in place of the window.
type StepUpParker interface {
	// Park stores the call as a pending approval whose approver must pass step-up for in.Scope, or
	// returns the caller's still-open park of the same method and path.
	Park(ctx context.Context, in Parking) (Parked, error)
	// ConsumeStepUpReplay reports whether ctx carries the replay marker of an approved park for scope,
	// method and path, and spends it: it answers true once per approval, for its requester, before the
	// marker expires, and false for anything else, a marker forged or reused included.
	ConsumeStepUpReplay(ctx context.Context, scope, method, path string) (bool, error)
}

// Parking is one call to park. Path is the request path with its query, exactly as the replay will
// carry it; Body is the exact request body, stored encrypted and replayed byte for byte.
type Parking struct {
	Scope                      string
	Category                   string
	RequesterID, RequesterName string
	APIKeyID                   string
	EnvironmentID              string
	Method, Path, RoutePattern string
	ResourceName               string
	Body                       []byte
	// ApproverPermission is the key an approver must hold at the environment, on top of approvals.decide.
	ApproverPermission string
}

// Parked is the approval a park created or reused.
type Parked struct {
	ID                string
	RequiredApprovers int
	ExpiresAt         time.Time
	// Created is false when an open park of the same call was handed back.
	Created bool
}

// StepUpKey names the step-up parker; the approvals module provides it.
var StepUpKey = module.NewKey[StepUpParker]("approvals.stepup")

// stepUpReplayKey is unexported, so only this package can put a marker in a context: an HTTP
// request has no way to set a context value, and a module can only reach it through WithStepUpReplay.
type stepUpReplayKey struct{}

// StepUpReplay is the marker on the context of an approved park's replay. Token is a one-time secret
// minted for this replay; only its hash is stored, and ConsumeStepUpReplay spends it.
type StepUpReplay struct {
	ApprovalID string
	Token      string
}

// WithStepUpReplay returns ctx marked as the replay of approval m.ApprovalID. Only the approvals
// module's execute path calls it; the marker is worthless without the matching stored token.
func WithStepUpReplay(ctx context.Context, m StepUpReplay) context.Context {
	return context.WithValue(ctx, stepUpReplayKey{}, m)
}

// StepUpReplayFrom returns the replay marker on ctx, if any.
func StepUpReplayFrom(ctx context.Context) (StepUpReplay, bool) {
	m, ok := ctx.Value(stepUpReplayKey{}).(StepUpReplay)
	return m, ok && m.ApprovalID != "" && m.Token != ""
}

// ConsumeStepUpReplay spends the replay marker on ctx through parker; a nil parker (no approvals
// module linked) accepts nothing, so the route falls back to demanding a live window.
func ConsumeStepUpReplay(ctx context.Context, parker StepUpParker, scope, method, path string) (bool, error) {
	if parker == nil {
		return false, nil
	}
	if _, ok := StepUpReplayFrom(ctx); !ok {
		return false, nil
	}
	return parker.ConsumeStepUpReplay(ctx, scope, method, path)
}
