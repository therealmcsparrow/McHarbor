// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package registry

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

// TestLinkErrorAnswersTheExpiredSecretCode: a password read refused because the linked secret
// expired answers the registry's own expiry code, not a generic failure; with no vault to ask
// whether the caller may view the secret, the name is withheld.
func TestLinkErrorAnswersTheExpiredSecretCode(t *testing.T) {
	err := fmt.Errorf("reading registry password: %w", &secrets.SecretExpiredError{Name: "REG_PASS", ID: "s1"})
	rec := httptest.NewRecorder()
	if !(&Handler{}).respondLinkError(rec, httptest.NewRequest(http.MethodPost, "/x", nil), err) {
		t.Fatal("the expiry refusal was not answered")
	}
	body := rec.Body.String()
	if rec.Code != http.StatusConflict || !strings.Contains(body, string(ErrRegistrySecretExpiredHidden)) || strings.Contains(body, "REG_PASS") {
		t.Fatalf("answer = %d %s, want 409 %s without the name", rec.Code, body, ErrRegistrySecretExpiredHidden)
	}
}
