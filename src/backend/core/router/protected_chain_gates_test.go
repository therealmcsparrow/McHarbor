// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package router

import (
	"net/http"

	"github.com/therealmcsparrow/mcharbor/core/middleware"
)

// installChainOrderGates installs the two module gates the way the approvals and mfa
// modules do: MFA enrolment after the session on every protected route, approvals before
// the audit fallback, also on every route.
func installChainOrderGates(app *AppDeps, mfaCheck middleware.MFAEnrollmentCheck, approval func(http.Handler) http.Handler) {
	if err := app.UseProtected(ProtectedGate{Name: "mfa-enrollment", Phase: PhaseAfterSession, Middleware: middleware.MFAEnrollmentGate(mfaCheck)}); err != nil {
		panic(err) // panic-ok: test fixture wiring
	}
	if err := app.UseProtected(ProtectedGate{Name: "approval", Phase: PhaseBeforeAudit, Middleware: approval}); err != nil {
		panic(err) // panic-ok: test fixture wiring
	}
}
