// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package signin

import (
	"net/http"

	"github.com/therealmcsparrow/mcharbor/core/module"
)

// SudoScopePasskeys is the step-up scope adding or removing one's own passkey needs: a hijacked session
// must not be able to plant a credential that outlives it.
const SudoScopePasskeys = "passkeys.manage"

// PasskeyHost is the auth module's half of a passkey sign-in: everything around the credential check that a
// password sign-in also goes through. Every method that refuses has written the response.
type PasskeyHost interface {
	// AddressAllowed refuses a client address that is locked out.
	AddressAllowed(w http.ResponseWriter, r *http.Request) bool
	// Refuse counts a failed attempt against the address and answers as a wrong password does; reason is
	// for the audit log only.
	Refuse(w http.ResponseWriter, r *http.Request, reason string)
	// Complete signs userID in, unless the account is disabled, locked or a service principal. The passkey
	// must have been verified, user verification included, so no second factor is asked.
	Complete(w http.ResponseWriter, r *http.Request, userID string)
}

// PasskeyKey names the PasskeyHost the auth module provides.
var PasskeyKey = module.NewKey[PasskeyHost]("signin.passkey_host")
