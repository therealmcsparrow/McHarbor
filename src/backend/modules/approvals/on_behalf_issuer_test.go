// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package approvals

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

// fakeIssuers answers IssuersOf from a map; a key it does not know has no recorded issuer.
type fakeIssuers map[string][]string

func (f fakeIssuers) IssuersOf(_ context.Context, keyID string) ([]string, error) {
	return f[keyID], nil
}

func decideKey(id string) *rbac.APIKeyPrincipal {
	return &rbac.APIKeyPrincipal{KeyID: id, Scopes: []rbac.Permission{"*"}}
}

// TestOnBehalfKeyIssuerCannotApproveOwnRequest: whoever issued the integration's key could name
// any approver, so their own requests are out of its reach; everyone else's are not.
func TestOnBehalfKeyIssuerCannotApproveOwnRequest(t *testing.T) {
	ob := newOnBehalfFixture(t)
	ob.h.issuers = fakeIssuers{"k-alice": {"u-alice"}, "k-carol": {"u-carol"}}
	ob.rule(t, CategoryContainerRemove, 1)
	id := ob.held(t, "u-alice")

	for _, body := range []string{`{"approve":true,"onBehalfOf":"bob"}`, `{"approve":false,"onBehalfOf":"bob"}`} {
		ob.wantRefused(t, ob.decideWithKey(t, "svc", id, body, decideKey("k-alice")), id, http.StatusForbidden, "on_behalf_key_issuer")
	}
	if got := ob.refusalDetails(t, id); len(got) != 2 {
		t.Fatalf("audited %d refusals, want 2: %q", len(got), got)
	}
	if rec := ob.decideWithKey(t, "svc", id, `{"approve":true,"onBehalfOf":"bob"}`, decideKey("k-carol")); rec.Code != http.StatusOK {
		t.Fatalf("a key someone else issued: %d %s", rec.Code, rec.Body.String())
	}
}

// TestOnBehalfVoteFailsClosedWithoutIssuerLookup: a missing provider must refuse, not skip.
func TestOnBehalfVoteFailsClosedWithoutIssuerLookup(t *testing.T) {
	ob := newOnBehalfFixture(t)
	ob.h.issuers = nil
	ob.rule(t, CategoryContainerRemove, 1)
	id := ob.held(t, "u-alice")
	if rec := ob.decideWithKey(t, "svc", id, `{"approve":true,"onBehalfOf":"bob"}`, decideKey("k")); rec.Code != http.StatusInternalServerError {
		t.Fatalf("no issuer lookup: %d %s, want 500", rec.Code, rec.Body.String())
	}
	if req := ob.request(t, id); len(req.Decisions) != 0 {
		t.Fatalf("a decision was recorded: %+v", req.Decisions)
	}
}

// TestApprovalReadsStayInsideKeyEnvironments: a key limited to one environment neither lists nor
// opens another environment's requests; a session and an unlimited key see them.
func TestApprovalReadsStayInsideKeyEnvironments(t *testing.T) {
	ob := newOnBehalfFixture(t)
	ob.rule(t, CategoryContainerRemove, 1)
	id := ob.held(t, "u-alice") // filed on e1
	mux := chi.NewRouter()
	mux.Get("/api/approvals", ob.h.HandleList)
	mux.Get("/api/approvals/{id}", ob.h.HandleGet)
	get := func(path string, key *rbac.APIKeyPrincipal) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		ctx := context.WithValue(req.Context(), auth.UserContextKey, &auth.User{ID: "svc", Username: "svc"})
		if key != nil {
			ctx = rbac.WithAPIKey(ctx, key)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req.WithContext(ctx))
		return rec
	}
	fenced := func(env string) *rbac.APIKeyPrincipal {
		k := decideKey("k")
		k.EnvironmentIDs = []string{env}
		return k
	}
	for _, c := range []struct {
		name string
		key  *rbac.APIKeyPrincipal
		want int
	}{{"session", nil, 1}, {"unlimited key", decideKey("k"), 1}, {"key of e1", fenced("e1"), 1}, {"key of e2", fenced("e2"), 0}} {
		rec := get("/api/approvals", c.key)
		var list struct {
			Data struct {
				Items []Request `json:"items"`
			} `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || rec.Code != http.StatusOK || len(list.Data.Items) != c.want {
			t.Errorf("%s: list %d with %d rows (%v), want %d: %s", c.name, rec.Code, len(list.Data.Items), err, c.want, rec.Body.String())
		}
		status := http.StatusOK
		if c.want == 0 {
			status = http.StatusNotFound
		}
		if rec := get("/api/approvals/"+id, c.key); rec.Code != status {
			t.Errorf("%s: get %d, want %d", c.name, rec.Code, status)
		}
	}
}
