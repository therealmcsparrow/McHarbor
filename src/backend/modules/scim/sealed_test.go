// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package scim

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/unseal"
)

// TestSealedBearerIsRetriedNotRejected guards provisioning: an identity provider that calls a sealed node
// must hear "later", because a 401 makes several of them disable the connection.
func TestSealedBearerIsRetriedNotRejected(t *testing.T) {
	svc, _, enc := newRingedSCIM(t, true)
	enc.Seal()
	h := BearerAuth(svc)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("a sealed node let the request through") }))
	r := httptest.NewRequest(http.MethodGet, "/scim/v2/Users", nil)
	r.Header.Set("Authorization", "Bearer scim_"+strings.Repeat("ab", 32))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	if rec.Code != http.StatusServiceUnavailable || rec.Header().Get("Retry-After") == "" || !strings.Contains(rec.Body.String(), string(unseal.ErrVaultSealed)) {
		t.Fatalf("status %d, Retry-After %q, body %s", rec.Code, rec.Header().Get("Retry-After"), rec.Body.String())
	}
}
