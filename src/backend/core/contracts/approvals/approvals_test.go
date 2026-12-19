// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package approvals

import (
	"context"
	"errors"
	"testing"
)

type recorder struct {
	calls []string
	err   error
}

func (r *recorder) Propose(_ context.Context, p Proposal) (string, error) {
	r.calls = append(r.calls, "propose:"+p.Subject.Kind+"/"+p.Subject.ID)
	return "a1", r.err
}

func (r *recorder) Redeem(_ context.Context, id, requesterID string, s Subject) error {
	r.calls = append(r.calls, "redeem:"+id+":"+requesterID+":"+s.Kind+"/"+s.ID)
	return r.err
}

func (r *recorder) Cancel(_ context.Context, id, requesterID string, s Subject) error {
	r.calls = append(r.calls, "cancel:"+id+":"+requesterID+":"+s.Kind+"/"+s.ID)
	return r.err
}

func TestAbsentProposerFailsClosed(t *testing.T) {
	ctx := context.Background()
	if _, err := Propose(ctx, nil, Proposal{}); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("Propose with no approvals module = %v, want ErrUnavailable: a two-person rule must fail closed", err)
	}
	if err := Redeem(ctx, nil, "a1", "u1", Subject{Kind: "secret.reveal", ID: "s1"}); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("Redeem with no approvals module = %v, want ErrUnavailable: no approval may be assumed", err)
	}
	if err := Cancel(ctx, nil, "a1", "u1", Subject{}); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("Cancel with no approvals module = %v, want ErrUnavailable", err)
	}
}

func TestHelpersPassThroughInOrder(t *testing.T) {
	ctx := context.Background()
	r := &recorder{}
	subject := Subject{Kind: "secret.reveal", ID: "s1"}
	if id, err := Propose(ctx, r, Proposal{Subject: subject}); err != nil || id != "a1" {
		t.Fatalf("Propose = %q, %v", id, err)
	}
	if err := Redeem(ctx, r, "a1", "u1", subject); err != nil {
		t.Fatal(err)
	}
	if err := Cancel(ctx, r, "a1", "u1", subject); err != nil {
		t.Fatal(err)
	}
	want := []string{"propose:secret.reveal/s1", "redeem:a1:u1:secret.reveal/s1", "cancel:a1:u1:secret.reveal/s1"}
	if len(r.calls) != len(want) {
		t.Fatalf("calls = %v, want %v", r.calls, want)
	}
	for i := range want {
		if r.calls[i] != want[i] {
			t.Fatalf("call %d = %q, want %q", i, r.calls[i], want[i])
		}
	}
	r.err = ErrNotRedeemable
	if err := Redeem(ctx, r, "a1", "u2", subject); !errors.Is(err, ErrNotRedeemable) {
		t.Fatalf("Redeem = %v, want the provider's refusal passed through", err)
	}
}
