// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package apikeys is the contract through which other modules read API key facts without querying a
// table the api_keys module owns: alerts lists keys due for rotation, approvals asks who issued a key.
//
// Layer: platform.
package apikeys

import (
	"context"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/module"
)

// KeyInfo is the metadata of one active, long-lived API key. CreatedAt and ExpiresAt are the
// stored timestamps as text; ExpiresAt is empty for a key that never expires. No secret or hash is carried.
type KeyInfo struct {
	ID        string
	Name      string
	Owner     string
	CreatedAt string
	ExpiresAt string
}

// AlertReader lists the keys an alert may observe. Short-lived keys minted by a token exchange
// are never listed: they expire within the hour by design and would alert on every pipeline run.
// Each call is bounded; when more keys qualify, the ones its ordering ranks first are kept.
type AlertReader interface {
	// ActiveByAge lists active keys, oldest first.
	ActiveByAge(ctx context.Context) ([]KeyInfo, error)
	// ActiveExpiringAfter lists active keys that expire after the given time, soonest first.
	ActiveExpiringAfter(ctx context.Context, after time.Time) ([]KeyInfo, error)
}

// AlertReaderKey names the AlertReader the api_keys module provides.
var AlertReaderKey = module.NewKey[AlertReader]("api_keys.alert_reader")

// SudoScopeEdit is the step-up scope an edit of an API key needs: a session must re-prove
// itself before it can change a credential's grants, allow-list or signing. modules/auth lists
// it in its closed scope set.
const SudoScopeEdit = "api_keys.edit"

// VouchedKeyIssuers names the people behind a service principal's key, so a decision carried by
// that key can be refused on a request one of them filed.
type VouchedKeyIssuers interface {
	// IssuersOf returns the user ids that minted the key, allowed its principal on-behalf keys, or
	// wrote the trust policy it came from. An unknown key is an error, never an empty answer.
	IssuersOf(ctx context.Context, keyID string) ([]string, error)
}

// VouchedKeyIssuersKey names the VouchedKeyIssuers the api_keys module provides.
var VouchedKeyIssuersKey = module.NewKey[VouchedKeyIssuers]("api_keys.vouched_key_issuers")
