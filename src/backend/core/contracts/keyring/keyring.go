// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package keyring is the contract the vault seal uses to move the encryption key ring to a new
// master: read the stored rows, re-wrap them inside the seal's own transaction, and rotate the data
// key afterwards. The encryptionkeys module implements it; the unseal module consumes it.
//
// Layer: platform.
package keyring

import (
	"context"
	"database/sql"

	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/module"
)

// Ring is the part of the key ring a master change needs.
type Ring interface {
	// Loaded reports whether this node holds a ring; an install still waiting for the switch has none.
	Loaded() bool
	// RunActive reports whether a re-encryption run is in progress.
	RunActive(ctx context.Context) (bool, error)
	// Keys returns every stored ring row, wrapped.
	Keys(ctx context.Context) ([]encryption.WrappedKey, error)
	// RewrapTx stores re-wrapped rows inside tx, each a compare-and-swap on the value read before
	// (old, by kid), so a concurrent change rolls the caller's whole transaction back.
	RewrapTx(ctx context.Context, tx *sql.Tx, old map[string]string, keys []encryption.WrappedKey) error
	// Reload reads the stored ring into the encryption service again.
	Reload(ctx context.Context) error
	// RotateDataKey makes a new data key active and starts the re-encryption run; a non-empty kid
	// with an error means the rotation committed and only a later step failed.
	RotateDataKey(ctx context.Context) (string, error)
	// PreviousMasterReport says whether anything stored still needs the previous master (a ring row, a v1
	// value, a legacy fingerprint, database.json) and names the first blocking column; with no previous
	// master loaded it reports nothing needed, so a caller also checks that one is loaded.
	PreviousMasterReport(ctx context.Context) (PreviousReport, error)
}

// PreviousReport is the answer of PreviousMasterReport; Reasons are fixed keys a UI translates.
type PreviousReport struct {
	Needed         bool     `json:"needed"`
	Reasons        []string `json:"reasons,omitempty"`
	BlockingColumn string   `json:"blockingColumn,omitempty"`
}

// Key names the ring in a module plan; the encryptionkeys module provides it.
var Key = module.NewKey[Ring]("keyring")
