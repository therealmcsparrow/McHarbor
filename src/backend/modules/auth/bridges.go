// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package auth serves the login, session, profile and password-policy endpoints and the bridges plugins use for external login and MFA.
package auth

import (
	"context"

	coreauth "github.com/therealmcsparrow/mcharbor/core/auth"
	mfac "github.com/therealmcsparrow/mcharbor/core/contracts/mfa"
)

// A login that lands on an MFA-enrolled account has to raise a challenge and
// verify the code before a session is issued. The mfa module owns enrolment,
// challenges and verification; a module must not import another module, so
// the contract lives in core/contracts/mfa and main.go passes the mfa module's
// verifier in.
//
// That verifier translates the mfa module's sentinel errors into the ones below
// so errors.Is keeps working on this side of the boundary.

// MFAVerifier is the second-factor half of the login flow.
type MFAVerifier = mfac.Verifier

// MFAEnrollment is the security.mfa_required check the login and session reads raise
// the enrolment flag from; the mfa module provides it.
type MFAEnrollment = mfac.EnrollmentPolicy

// noEnrollment is the fallback when no policy is injected: nobody owes enrolment, which
// matches a deployment without the MFA module mounted.
type noEnrollment struct{}

func (noEnrollment) EnrollmentOwed(context.Context, *coreauth.User) (bool, error) { return false, nil }

// Sentinels the login handler distinguishes. The verifier maps the mfa
// module's equivalents onto these.
var (
	// ErrMFAChallengeInvalid — unknown, expired or already-consumed challenge.
	ErrMFAChallengeInvalid = mfac.ErrChallengeInvalid
	// ErrMFAInvalidCode — the submitted code did not verify.
	ErrMFAInvalidCode = mfac.ErrInvalidCode
	// ErrMFANotEnrolled — the account has no confirmed second factor.
	ErrMFANotEnrolled = mfac.ErrNotEnrolled
)

// noMFA is the fallback when no bridge is injected. It reports every account
// as having no second factor, which matches a deployment without the MFA
// module mounted; it never silently accepts a code.
type noMFA struct{}

func (noMFA) IsEnabled(context.Context, string) (bool, error)         { return false, nil }
func (noMFA) CreateChallenge(context.Context, string) (string, error) { return "", ErrMFANotEnrolled }
func (noMFA) PeekChallenge(context.Context, string) (string, error) {
	return "", ErrMFAChallengeInvalid
}
func (noMFA) VerifyForLogin(context.Context, string, string) error { return ErrMFANotEnrolled }
func (noMFA) ConsumeChallenge(context.Context, string) (string, error) {
	return "", ErrMFAChallengeInvalid
}
