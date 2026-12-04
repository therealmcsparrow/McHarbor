// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package mfa

import (
	"errors"
	"fmt"
	"testing"

	mfac "github.com/therealmcsparrow/mcharbor/core/contracts/mfa"
)

// TestTranslateMFAErrorMapsOntoTheContract: the login flow matches the contract's
// sentinels with errors.Is, so each of this module's must map onto its counterpart,
// wrapped or not, and anything else passes through.
func TestTranslateMFAErrorMapsOntoTheContract(t *testing.T) {
	for in, want := range map[error]error{
		ErrChallengeInvalid: mfac.ErrChallengeInvalid,
		ErrInvalidCode:      mfac.ErrInvalidCode,
		fmt.Errorf("wrapped: %w", ErrNotEnrolled): mfac.ErrNotEnrolled,
	} {
		if got := translateMFAError(in); !errors.Is(got, want) {
			t.Errorf("translateMFAError(%v) = %v, want %v", in, got, want)
		}
	}
	other := errors.New("db down")
	if got := translateMFAError(other); !errors.Is(got, other) || translateMFAError(nil) != nil {
		t.Fatalf("other errors and nil must pass through, got %v", got)
	}
}
