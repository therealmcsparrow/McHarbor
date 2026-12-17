// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package signin

import (
	"context"
	"net/http/httptest"
	"testing"
)

type recorder struct {
	got   []SignIn
	withR []bool
}

func (r *recorder) RecordSignIn(_ context.Context, req RequestInfo, s SignIn) {
	r.got = append(r.got, s)
	r.withR = append(r.withR, req.Request != nil)
}

func TestRecordWithNoProviderIsANoOp(t *testing.T) {
	Record(context.Background(), nil, RequestInfo{}, SignIn{UserID: "u1", SessionID: "s1"})
}

func TestRecordSkipsAnIncompleteSignIn(t *testing.T) {
	r := &recorder{}
	Record(context.Background(), r, RequestInfo{}, SignIn{UserID: "", SessionID: "s1"})
	Record(context.Background(), r, RequestInfo{}, SignIn{UserID: "u1", SessionID: ""})
	if len(r.got) != 0 {
		t.Fatalf("recorded %d incomplete sign-ins; a sign-in without a user or a session is not one", len(r.got))
	}
}

func TestRecordPassesTheRequestThrough(t *testing.T) {
	r := &recorder{}
	req := httptest.NewRequest("GET", "/api/identity-providers/p1/callback", nil)
	Record(context.Background(), r, RequestInfo{Request: req}, SignIn{UserID: "u1", Username: "sam", SessionID: "s1"})
	Record(context.Background(), r, RequestInfo{}, SignIn{UserID: "u1", SessionID: "s2"})
	if len(r.got) != 2 || !r.withR[0] || r.withR[1] {
		t.Fatalf("got %+v with request %v", r.got, r.withR)
	}
}
