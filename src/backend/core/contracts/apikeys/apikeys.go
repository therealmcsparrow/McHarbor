// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package apikeys is the contract through which the alerts module reads the API keys it raises
// rotation and expiry alerts for, so it does not query a table (and columns) the api_keys module owns.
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
