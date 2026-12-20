// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package pluginruntime

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

type sessionSourceSpy struct {
	gotReq  *http.Request
	gotUser string
	calls   string
}

func (s *sessionSourceSpy) IssueSession(userID string) (string, int, error) {
	s.calls += "plain;"
	s.gotUser = userID
	return "s-plain", 60, nil
}

func (s *sessionSourceSpy) IssueSessionForRequest(r *http.Request, userID string) (string, int, error) {
	s.calls += "request;"
	s.gotReq, s.gotUser = r, userID
	return "s-req", 60, nil
}

func (s *sessionSourceSpy) SessionCookieName() string          { return "c" }
func (s *sessionSourceSpy) SessionIsSecure(*http.Request) bool { return false }

// TestSessionAdapterForwardsTheSignInRequest: the request a plugin signs a user in on must reach
// the host untouched, or the sign-in history records an unknown client.
func TestSessionAdapterForwardsTheSignInRequest(t *testing.T) {
	spy := &sessionSourceSpy{}
	adapter := &sessionIssuerAdapter{source: spy}
	req := httptest.NewRequest(http.MethodGet, "/cb", nil)
	id, _, err := adapter.IssueSessionForRequest(req, "u1")
	if err != nil || id != "s-req" || spy.gotReq != req || spy.gotUser != "u1" || spy.calls != "request;" {
		t.Fatalf("id=%q err=%v calls=%q req forwarded=%v user=%q", id, err, spy.calls, spy.gotReq == req, spy.gotUser)
	}
	if id, _, err := adapter.IssueSession("u2"); err != nil || id != "s-plain" || spy.calls != "request;plain;" {
		t.Fatalf("IssueSession went to %q (calls %q, err %v)", id, spy.calls, err)
	}
}
