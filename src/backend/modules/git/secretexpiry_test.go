// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package git

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

// TestLinkErrorAnswersTheExpiredSecretCode: a credential read refused because the linked secret
// expired answers the Git module's own expiry code, not a generic failure; with no vault to ask
// whether the caller may view the secret, the name is withheld.
func TestLinkErrorAnswersTheExpiredSecretCode(t *testing.T) {
	err := fmt.Errorf("syncing repository: %w", &secrets.SecretExpiredError{Name: "GIT_TOKEN", ID: "s1"})
	rec := httptest.NewRecorder()
	if !(&Handler{}).respondLinkError(rec, httptest.NewRequest(http.MethodPost, "/x", nil), err) {
		t.Fatal("the expiry refusal was not answered")
	}
	body := rec.Body.String()
	if rec.Code != http.StatusConflict || !strings.Contains(body, string(ErrGitSecretExpiredHidden)) || strings.Contains(body, "GIT_TOKEN") {
		t.Fatalf("answer = %d %s, want 409 %s without the name", rec.Code, body, ErrGitSecretExpiredHidden)
	}
}
