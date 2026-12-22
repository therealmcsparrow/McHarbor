// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package encryptionkeys

import (
	"context"
	"database/sql"
	"errors"

	"github.com/therealmcsparrow/mcharbor/core/contracts/keyring"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
)

// ringContract is the keyring.Ring this module provides to the vault seal.
type ringContract struct {
	store   *Store
	ring    *Reloader
	rekeyer *Rekeyer
	report  func(context.Context) (PreviousReport, error)
}

var _ keyring.Ring = (*ringContract)(nil)

// NewRingContract returns the keyring.Ring over this module's store, reloader, re-encryption worker
// and previous-master report; a nil report reports nothing needed (a build without the service).
func NewRingContract(store *Store, ring *Reloader, rekeyer *Rekeyer, report func(context.Context) (PreviousReport, error)) keyring.Ring {
	return &ringContract{store: store, ring: ring, rekeyer: rekeyer, report: report}
}

func (c *ringContract) PreviousMasterReport(ctx context.Context) (keyring.PreviousReport, error) {
	if c.report == nil {
		return keyring.PreviousReport{}, nil
	}
	r, err := c.report(ctx)
	if err != nil {
		return keyring.PreviousReport{}, err
	}
	return keyring.PreviousReport{Needed: r.Needed, Reasons: r.Reasons, BlockingColumn: r.BlockingColumn}, nil
}

func (c *ringContract) Loaded() bool {
	return c.ring != nil && c.ring.State().Loaded
}

func (c *ringContract) RunActive(ctx context.Context) (bool, error) {
	if c.store == nil {
		return false, encryption.ErrNoRing
	}
	run, err := c.store.RunningRun(ctx)
	return run != nil, err
}

func (c *ringContract) Keys(ctx context.Context) ([]encryption.WrappedKey, error) {
	if c.store == nil {
		return nil, encryption.ErrNoRing
	}
	return c.store.Keys(ctx)
}

func (c *ringContract) RewrapTx(ctx context.Context, tx *sql.Tx, old map[string]string, keys []encryption.WrappedKey) error {
	if c.store == nil {
		return encryption.ErrNoRing
	}
	return c.store.RewrapKeysTx(ctx, tx, old, keys)
}

func (c *ringContract) Reload(ctx context.Context) error {
	if c.ring == nil {
		return encryption.ErrNoRing
	}
	return c.ring.Reload(ctx)
}

func (c *ringContract) RotateDataKey(ctx context.Context) (string, error) {
	if c.rekeyer == nil {
		return "", encryption.ErrNoRing
	}
	kid, err := c.rekeyer.RotateDataKey(ctx)
	if errors.Is(err, ErrRunActive) {
		return kid, nil
	}
	return kid, err
}
