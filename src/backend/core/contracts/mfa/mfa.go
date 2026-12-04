// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package mfa is the second-factor contract the login flow verifies through: the mfa
// module owns enrolment, challenges and codes, and the auth module never imports it.
//
// Layer: platform.
package mfa

import (
	"context"
	"errors"

	"github.com/therealmcsparrow/mcharbor/core/auth"

	"github.com/therealmcsparrow/mcharbor/core/module"
)

// Verifier is the second-factor half of the login flow.
type Verifier interface {
	// IsEnabled reports whether the account has a confirmed second factor.
	IsEnabled(ctx context.Context, userID string) (bool, error)
	// CreateChallenge opens a pending challenge and returns its id.
	CreateChallenge(ctx context.Context, userID string) (string, error)
	// PeekChallenge returns the challenge's user id without consuming it.
	PeekChallenge(ctx context.Context, challengeID string) (string, error)
	// VerifyForLogin checks a submitted code against the user's factor.
	VerifyForLogin(ctx context.Context, userID, code string) error
	// ConsumeChallenge burns the challenge so a code cannot be replayed.
	ConsumeChallenge(ctx context.Context, challengeID string) (string, error)
}

// Sentinels the login handler distinguishes; a Verifier maps its own failures onto them.
var (
	// ErrChallengeInvalid is an unknown, expired or already-consumed challenge.
	ErrChallengeInvalid = errors.New("mfa challenge invalid")
	// ErrInvalidCode is a submitted code that did not verify.
	ErrInvalidCode = errors.New("mfa code invalid")
	// ErrNotEnrolled is an account with no confirmed second factor.
	ErrNotEnrolled = errors.New("mfa not enrolled")
)

// Key names the verifier in a module plan; the mfa module provides it.
var Key = module.NewKey[Verifier]("mfa.verifier")

// EnrollmentPolicy reports whether a signed-in user still owes enrolment under
// security.mfa_required: login raises the flag from it, and the session gate holds on it.
type EnrollmentPolicy interface {
	EnrollmentOwed(ctx context.Context, user *auth.User) (bool, error)
}

// EnrollmentKey names the enrolment policy in a module plan; the mfa module provides it.
var EnrollmentKey = module.NewKey[EnrollmentPolicy]("mfa.enrollment")
