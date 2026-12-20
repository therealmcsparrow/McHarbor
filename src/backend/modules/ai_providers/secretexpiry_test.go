// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package ai_providers

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

// TestLinkErrorAnswersTheExpiredSecretCode: a credential read refused because the linked secret
// expired answers the AI providers' own expiry code, not a generic failure; with no vault to ask
// whether the caller may view the secret, the name is withheld.
func TestLinkErrorAnswersTheExpiredSecretCode(t *testing.T) {
	err := fmt.Errorf("decrypting connection: %w", &secrets.SecretExpiredError{Name: "OPENAI_KEY", ID: "s1"})
	rec := httptest.NewRecorder()
	if !(&Handler{}).respondLinkError(rec, httptest.NewRequest(http.MethodPost, "/x", nil), err) {
		t.Fatal("the expiry refusal was not answered")
	}
	body := rec.Body.String()
	if rec.Code != http.StatusConflict || !strings.Contains(body, string(ErrAIProviderSecretExpiredHidden)) || strings.Contains(body, "OPENAI_KEY") {
		t.Fatalf("answer = %d %s, want 409 %s without the name", rec.Code, body, ErrAIProviderSecretExpiredHidden)
	}
}
