// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package approvals is the contract a module uses to hold a host subject that is not a replayable
// route, such as a secret reveal, for a second person's approval without importing the approvals
// module. The approvals module provides it on its own tables.
//
// Layer: platform.
package approvals

import (
	"context"
	"errors"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/module"
)

// Proposer queues an approval for a host subject that is not a replayable route, such as a secret reveal.
type Proposer interface {
	// Propose answers the queued proposal, or the requester's still-open one for the same subject
	// and change, with the expiry that proposal really has.
	Propose(ctx context.Context, p Proposal) (Proposed, error)
	// Redeem atomically spends an approved proposal for its requester and subject; it fails when the
	// proposal is pending, denied, expired, spent, or older than its redeem window.
	Redeem(ctx context.Context, id, requesterID string, subject Subject) error
	// Cancel withdraws the requester's open proposal for subject; an id for another subject is not found.
	Cancel(ctx context.Context, id, requesterID string, subject Subject) error
	// Supersede withdraws an open proposal for subject because actorID replaced the change it asks
	// for, recording actorID, not the requester, as the one who cancelled it.
	Supersede(ctx context.Context, id, actorID, actorName string, subject Subject) error
}

// Proposed is the proposal Propose queued or reused: its id and when it stops being decidable.
type Proposed struct {
	ID        string
	ExpiresAt time.Time
}

// Subject names what a proposal is about. Kind is also the request's category, so it reads as
// secret.reveal or secret.policy on the Approvals page. Fingerprint binds a proposal to the exact
// change it asks for: an open proposal is reused only for the same fingerprint, and Redeem refuses
// one whose fingerprint differs from the change being applied now.
type Subject struct{ Kind, ID, Name, EnvironmentID, Fingerprint string }

// Proposal is one request for approval of a subject. Summary carries names only, never values.
type Proposal struct {
	Subject                            Subject
	RequesterID, RequesterName, Reason string
	RequiredApprovers                  int
	ApproverPermission                 string
	// ApproverPrincipals, when set, narrows who may approve to these "user:<id>" and "role:<id>"
	// entries, matched at the subject's environment; empty means anyone holding ApproverPermission.
	ApproverPrincipals    []string
	Expires, RedeemWindow time.Duration
	Summary               map[string]string // names only, never values
}

// ProposerKey names the subject proposer; the approvals module provides it.
var ProposerKey = module.NewKey[Proposer]("approvals.proposer")

// ErrUnavailable is what Propose, Redeem and Cancel answer through a nil Proposer: the approvals
// module is not linked, so every two-person decision fails closed.
var ErrUnavailable = errors.New("approvals: no proposer is linked")

// Errors a Proposer answers with, so a consumer can map them to codes without importing the module.
var (
	// ErrNotRedeemable refuses a Redeem of a proposal that is pending, denied, expired, spent, past
	// its redeem window, or for another requester or subject.
	ErrNotRedeemable = errors.New("approvals: the approval cannot be redeemed")
	// ErrNotFound answers an id that names no proposal.
	ErrNotFound = errors.New("approvals: no such proposal")
	// ErrNotRequester refuses a Cancel by anyone but the requester.
	ErrNotRequester = errors.New("approvals: only the requester may cancel")
)

// Propose queues p through proposer, failing closed with ErrUnavailable when none is linked.
func Propose(ctx context.Context, proposer Proposer, p Proposal) (Proposed, error) {
	if proposer == nil {
		return Proposed{}, ErrUnavailable
	}
	return proposer.Propose(ctx, p)
}

// Redeem spends approval id through proposer, failing closed with ErrUnavailable when none is linked.
func Redeem(ctx context.Context, proposer Proposer, id, requesterID string, subject Subject) error {
	if proposer == nil {
		return ErrUnavailable
	}
	return proposer.Redeem(ctx, id, requesterID, subject)
}

// Cancel withdraws approval id through proposer, failing closed with ErrUnavailable when none is linked.
func Cancel(ctx context.Context, proposer Proposer, id, requesterID string, subject Subject) error {
	if proposer == nil {
		return ErrUnavailable
	}
	return proposer.Cancel(ctx, id, requesterID, subject)
}

// Supersede withdraws approval id for actorID through proposer, failing closed with ErrUnavailable
// when none is linked.
func Supersede(ctx context.Context, proposer Proposer, id, actorID, actorName string, subject Subject) error {
	if proposer == nil {
		return ErrUnavailable
	}
	return proposer.Supersede(ctx, id, actorID, actorName, subject)
}
