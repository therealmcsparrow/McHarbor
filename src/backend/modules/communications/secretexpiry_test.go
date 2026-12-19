// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package communications

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

// TestLinkErrorAnswersTheExpiredSecretCode: a channel whose linked setting expired answers the
// channel's own expiry code, not a generic failure; with no vault to ask whether the caller may
// view the secret, the name is withheld.
func TestLinkErrorAnswersTheExpiredSecretCode(t *testing.T) {
	err := fmt.Errorf("resolving vault links of channel %q: %w", "ops", &secrets.SecretExpiredError{Name: "SLACK_HOOK", ID: "s1"})
	rec := httptest.NewRecorder()
	if !(&Handler{}).respondLinkError(rec, httptest.NewRequest(http.MethodPost, "/x", nil), err) {
		t.Fatal("the expiry refusal was not answered")
	}
	body := rec.Body.String()
	if rec.Code != http.StatusConflict || !strings.Contains(body, string(ErrCommChannelSecretExpiredHidden)) || strings.Contains(body, "SLACK_HOOK") {
		t.Fatalf("answer = %d %s, want 409 %s without the name", rec.Code, body, ErrCommChannelSecretExpiredHidden)
	}
}
