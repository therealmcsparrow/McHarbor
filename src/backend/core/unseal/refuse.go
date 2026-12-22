// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package unseal

import (
	"errors"
	"net/http"

	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/response"
)

// RefuseSignIn is Refuse for a sign-in that needs a stored secret (a TOTP seed, an identity provider's
// client secret): its text sends the user to the unseal page instead of an administrator.
func RefuseSignIn(w http.ResponseWriter, r *http.Request, err error) bool {
	if !errors.Is(err, encryption.ErrVaultSealed) {
		return false
	}
	w.Header().Set("Retry-After", RetryAfterSeconds)
	response.ServiceUnavailableCode(w, r, ErrSignInSealed)
	return true
}

// RetryAfterSeconds is the Retry-After a sealed refusal carries; the unseal banner polls on its own.
const RetryAfterSeconds = "30"

// Refuse answers 503 err.seal.vault_sealed with Retry-After when err is the sealed vault, and reports
// whether it did; a handler calls it before its generic *Cause fallback.
func Refuse(w http.ResponseWriter, r *http.Request, err error) bool {
	if !errors.Is(err, encryption.ErrVaultSealed) {
		return false
	}
	w.Header().Set("Retry-After", RetryAfterSeconds)
	response.ServiceUnavailableCode(w, r, ErrVaultSealed)
	return true
}
