// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/router"
	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
)

// TestSealedValueHasItsOwnCode: a vault value refused because it is already ciphertext answers 400
// with err.secret.value_sealed, not the secret-name message, and the code exists in all six languages.
func TestSealedValueHasItsOwnCode(t *testing.T) {
	h := &Handler{app: &router.AppDeps{}}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/", nil)
	h.respondServiceError(rec, req, "create", fmt.Errorf("creating: %w", coresecrets.ErrValueSealed), ErrSecretCreateFailed)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status %d, want 400", rec.Code)
	}
	var body struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Code != string(ErrSecretValueSealed) {
		t.Fatalf("code %q, want %q", body.Code, ErrSecretValueSealed)
	}
	for _, lang := range []i18n.Lang{i18n.EN, i18n.NL, i18n.DE, i18n.ES, i18n.FR, i18n.PT} {
		if vaultMessages[lang][ErrSecretValueSealed] == "" {
			t.Errorf("%s has no message for %s", lang, ErrSecretValueSealed)
		}
	}
}
