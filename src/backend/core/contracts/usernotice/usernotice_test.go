// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package usernotice

import (
	"context"
	"errors"
	"testing"
)

type recorder struct {
	userID string
	notice Notice
	err    error
}

func (r *recorder) NotifyUser(_ context.Context, userID string, n Notice) error {
	r.userID, r.notice = userID, n
	return r.err
}

func TestSendWithNoProviderIsANoOp(t *testing.T) {
	if err := Send(context.Background(), nil, "u1", Notice{Title: "t", Message: "m"}); err != nil {
		t.Fatalf("Send with no in-app module linked = %v, want nil: absence is a valid state", err)
	}
}

func TestSendRefusesAnEmptyRecipient(t *testing.T) {
	r := &recorder{}
	if err := Send(context.Background(), r, " ", Notice{Title: "t", Message: "m"}); !errors.Is(err, ErrNoRecipient) {
		t.Fatalf("Send to an empty user = %v, want ErrNoRecipient: a per-user notice must never become a broadcast", err)
	}
	if r.userID != "" {
		t.Fatal("the provider was called for an empty recipient")
	}
}

func TestSendPassesThroughAndWrapsTheError(t *testing.T) {
	boom := errors.New("boom")
	r := &recorder{err: boom}
	err := Send(context.Background(), r, "u1", Notice{Title: "New sign-in", Message: "from 1.2.3.4"})
	if !errors.Is(err, boom) {
		t.Fatalf("Send = %v, want the provider's error wrapped", err)
	}
	if r.userID != "u1" || r.notice.Title != "New sign-in" {
		t.Fatalf("provider got %q %+v", r.userID, r.notice)
	}
}
