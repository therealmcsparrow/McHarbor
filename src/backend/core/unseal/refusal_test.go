// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package unseal

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/response"
)

// TestEveryCauseHelperRefusesASealedVault guards the one place that turns a sealed vault into its own
// answer: whatever generic failure a handler chose, the caller gets 503, the code and Retry-After.
func TestEveryCauseHelperRefusesASealedVault(t *testing.T) {
	helpers := map[string]func(http.ResponseWriter, *http.Request, i18n.MsgCode, error){
		"bad request": response.BadRequestCause, "conflict": response.ConflictCause, "not found": response.NotFoundCause,
		"internal": response.InternalErrorCause, "unavailable": response.ServiceUnavailableCause,
	}
	sealed := fmt.Errorf("deploying: %w", errors.Join(errors.New("other"), fmt.Errorf("reading password: %w", encryption.ErrVaultSealed)))
	for name, send := range helpers {
		t.Run(name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/", nil)
			r = r.WithContext(response.WithDetail(r.Context()))
			rec := httptest.NewRecorder()
			send(rec, r, i18n.ErrInternalServer, sealed)
			var body response.APIResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if rec.Code != http.StatusServiceUnavailable || body.Code != string(ErrVaultSealed) || rec.Header().Get("Retry-After") != RetryAfterSeconds {
				t.Fatalf("status %d, code %q, Retry-After %q", rec.Code, body.Code, rec.Header().Get("Retry-After"))
			}
			if body.Error == "" || strings.HasPrefix(body.Error, "err.") || body.Detail != "" {
				t.Fatalf("message %q, detail %q: want the translated text alone", body.Error, body.Detail)
			}
		})
	}
	rec := httptest.NewRecorder()
	response.InternalErrorCause(rec, httptest.NewRequest(http.MethodGet, "/", nil), i18n.ErrInternalServer, errors.New("disk full"))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("an ordinary failure became %d", rec.Code)
	}
}
