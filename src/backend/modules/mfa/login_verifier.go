// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package mfa

import (
	"context"
	"database/sql"
	"errors"

	mfac "github.com/therealmcsparrow/mcharbor/core/contracts/mfa"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

// loginVerifier adapts Service to the second-factor contract the login flow
// declares, translating this module's sentinel errors into the contract's
// so errors.Is keeps working across the boundary.
type loginVerifier struct {
	svc *Service
}

// NewEnrollmentPolicy builds the security.mfa_required check the login flow raises its
// enrolment flag from; the session gate this module contributes reads the same policy.
func NewEnrollmentPolicy(db *sql.DB, enc *encryption.Service, rbacSvc *rbac.Service) mfac.EnrollmentPolicy {
	return NewEnforcer(NewService(db, enc), rbac.NewMFAPolicy(db, rbacSvc))
}

// NewLoginVerifier builds the second-factor verifier the login flow uses.
func NewLoginVerifier(db *sql.DB, enc *encryption.Service) mfac.Verifier {
	return loginVerifier{svc: NewService(db, enc)}
}

// translateMFAError maps this module's sentinels onto the contract's.
func translateMFAError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ErrChallengeInvalid):
		return mfac.ErrChallengeInvalid
	case errors.Is(err, ErrInvalidCode):
		return mfac.ErrInvalidCode
	case errors.Is(err, ErrNotEnrolled):
		return mfac.ErrNotEnrolled
	default:
		return err
	}
}

// IsEnabled answers the login flow with the contract's sentinels.
func (v loginVerifier) IsEnabled(ctx context.Context, userID string) (bool, error) {
	ok, err := v.svc.IsEnabled(ctx, userID)
	return ok, translateMFAError(err)
}

// CreateChallenge answers the login flow with the contract's sentinels.
func (v loginVerifier) CreateChallenge(ctx context.Context, userID string) (string, error) {
	id, err := v.svc.CreateChallenge(ctx, userID)
	return id, translateMFAError(err)
}

// PeekChallenge answers the login flow with the contract's sentinels.
func (v loginVerifier) PeekChallenge(ctx context.Context, challengeID string) (string, error) {
	id, err := v.svc.PeekChallenge(ctx, challengeID)
	return id, translateMFAError(err)
}

// VerifyForLogin answers the login flow with the contract's sentinels.
func (v loginVerifier) VerifyForLogin(ctx context.Context, userID, code string) error {
	return translateMFAError(v.svc.VerifyForLogin(ctx, userID, code))
}

// ConsumeChallenge answers the login flow with the contract's sentinels.
func (v loginVerifier) ConsumeChallenge(ctx context.Context, challengeID string) (string, error) {
	id, err := v.svc.ConsumeChallenge(ctx, challengeID)
	return id, translateMFAError(err)
}
