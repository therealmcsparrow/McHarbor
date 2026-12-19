// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package approvals

import (
	"context"
	"errors"
	"testing"
	"time"

	approvalsc "github.com/therealmcsparrow/mcharbor/core/contracts/approvals"
)

// TestProposerReportsTheReusedRequestsExpiry: asking again for the same change an hour later hands
// back the open request, and the expiry reported is that request's, not an hour later than it.
func TestProposerReportsTheReusedRequestsExpiry(t *testing.T) {
	f := newFixture(t, allowAll{})
	ctx := context.Background()
	proposer := NewProposer(f.svc, nil)
	base := time.Now().UTC().Truncate(time.Second)
	f.svc.now = func() time.Time { return base }
	first, err := proposer.Propose(ctx, revealProposal("alice"))
	if err != nil {
		t.Fatal(err)
	}
	f.svc.now = func() time.Time { return base.Add(time.Hour) }
	again, err := proposer.Propose(ctx, revealProposal("alice"))
	if err != nil {
		t.Fatal(err)
	}
	if again.ID != first.ID {
		t.Fatalf("the open request was not reused: %s then %s", first.ID, again.ID)
	}
	req, err := f.svc.Get(ctx, first.ID)
	if err != nil {
		t.Fatal(err)
	}
	if again.ExpiresAt.Format(time.RFC3339) != req.ExpiresAt || !again.ExpiresAt.Equal(first.ExpiresAt) {
		t.Fatalf("reused request reports expiry %s, stored %s, first %s", again.ExpiresAt, req.ExpiresAt, first.ExpiresAt)
	}
}

// TestSupersedeRecordsWhoCancelled: a held change replaced by another admin is cancelled in that
// admin's name; a requester's own cancel is recorded as theirs.
func TestSupersedeRecordsWhoCancelled(t *testing.T) {
	f := newFixture(t, allowAll{})
	ctx := context.Background()
	proposer := NewProposer(f.svc, nil)
	held, err := proposer.Propose(ctx, policyProposal("alice", "fp-L1"))
	if err != nil {
		t.Fatal(err)
	}
	other := approvalsc.Subject{Kind: "secret.policy", ID: "sec2"}
	if err := proposer.Supersede(ctx, held.ID, "bob", "Bob", other); !errors.Is(err, approvalsc.ErrNotFound) {
		t.Fatalf("superseding through another subject = %v, want not found", err)
	}
	subject := approvalsc.Subject{Kind: "secret.policy", ID: "sec1", Fingerprint: "fp-L1"}
	if err := proposer.Supersede(ctx, held.ID, "bob", "Bob", subject); err != nil {
		t.Fatal(err)
	}
	req, err := f.svc.Get(ctx, held.ID)
	if err != nil {
		t.Fatal(err)
	}
	if req.Status != StatusCancelled || req.CancelledBy != "bob" || req.CancelledByName != "Bob" {
		t.Fatalf("superseded request = %s by %q (%q), want cancelled by bob", req.Status, req.CancelledBy, req.CancelledByName)
	}
	if err := proposer.Supersede(ctx, held.ID, "carol", "Carol", subject); !errors.Is(err, approvalsc.ErrNotRedeemable) {
		t.Fatalf("superseding a cancelled request = %v, want ErrNotRedeemable", err)
	}

	own, err := proposer.Propose(ctx, revealProposal("alice"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Cancel(ctx, own.ID, "alice"); err != nil {
		t.Fatal(err)
	}
	if req, err := f.svc.Get(ctx, own.ID); err != nil || req.CancelledBy != "alice" {
		t.Fatalf("requester cancel recorded %+v %v, want cancelled by alice", req, err)
	}
}
