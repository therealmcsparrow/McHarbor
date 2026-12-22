// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package unseal

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"

	"github.com/therealmcsparrow/mcharbor/core/dbconfig"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
)

// BootDeps is what the boot decision needs; the platform builds it after the database is migrated.
type BootDeps struct {
	DB      *sql.DB
	Enc     *encryption.Service
	DataDir string
	NodeID  string
	// Secret is MCHARBOR_SECRET: nodes prove their keys to each other with it.
	Secret string
	// Driver is the database driver opened; a shared database changes what disable returns.
	Driver string
	// MasterSource says where the master the platform installed came from, or MasterSourceNone.
	MasterSource encryption.MasterSource
	Logger       *slog.Logger
	// PostUnseal is the platform's step of the post-unseal sequence: boot the key ring.
	PostUnseal func(ctx context.Context) error
}

// Boot decides this node's seal state after the database opened, before any module mounts:
//   - seal off, no master configured: generate DATA_DIR/.encryption_key (today's first run, moved after the database);
//   - seal off with a master: nothing changes;
//   - seal on: stay sealed, ignoring and warning about any configured master.
//
// The caller boots the key ring itself when the result is not sealed; when it is, Install runs it.
func Boot(ctx context.Context, d BootDeps) (*Controller, error) {
	c, err := newController(d)
	if err != nil {
		return nil, err
	}
	cfg, err := c.store.Config(ctx)
	if err != nil {
		return nil, err
	}
	if cfg.State == ConfigDisabling {
		finished, err := c.finishInterruptedDisable(ctx, cfg)
		if err != nil {
			return nil, err
		}
		if !finished {
			cfg.State = ConfigEnabled
		} else {
			cfg.State = ConfigDisabled
		}
	}
	if !cfg.Enabled() {
		c.state = StateDisabled
		if d.Enc.Sealed() {
			key, err := encryption.GenerateKeyFile(d.DataDir)
			if err != nil {
				return nil, err
			}
			err = d.Enc.InstallMaster(key)
			clear(key)
			if err != nil {
				return nil, err
			}
		}
		// A boot key left over from an enable that never committed, or a disable that committed
		// before removing it: the master is installed, so the DSN moves back under it.
		if dbconfig.BootKeyExists(d.DataDir) {
			if err := dbconfig.ConvertToMaster(d.DataDir, d.Enc); err != nil {
				return nil, fmt.Errorf("moving database.json back to the master key: %w", err)
			}
			c.logger.Warn("database.json moved back from the boot key to the master key; the vault seal is off")
		}
		// After a disable the previous-master envelope stays until nothing needs it; load it now.
		c.installPrevious(ctx, d.Enc.KeyMaterial())
		return c, nil
	}
	if !d.Enc.Sealed() {
		c.ignoredMaterial = true
		master := d.Enc.KeyMaterial()
		if VerifyMasterCheck(master, cfg.SealID, cfg.MasterCheck) {
			c.currentKeyOnDisk = true
			c.logger.Error("the vault seal is on, but the CURRENT master key is configured in plain form; anyone with that file or variable opens every secret. Remove it.",
				"source", string(d.MasterSource))
		}
		clear(master)
		d.Enc.Seal()
		c.logger.Warn("the vault seal is on, so the configured master key is ignored; it opens nothing current, only backups taken before sealing. Remove it.",
			"source", string(d.MasterSource))
	}
	c.state = StateSealed
	c.bootSealed = true
	c.recordNode(ctx, "boot")
	c.logger.Warn("McHarbor started sealed: deploys that need secrets, credentials, notifications and backups wait until an administrator unseals it at /unseal or with `mcharbor unseal`")
	return c, nil
}

// finishInterruptedDisable resolves a disable that stopped between writing the key file and its commit.
// When the configured master passes the master check it is the seal's own master: the disable is
// finished, so an install never looks sealed while its key sits in the data dir. Otherwise the seal
// stays on (state back to enabled) and finished is false.
func (c *Controller) finishInterruptedDisable(ctx context.Context, cfg Config) (finished bool, err error) {
	master := c.enc.KeyMaterial()
	defer clear(master)
	if master == nil || !VerifyMasterCheck(master, cfg.SealID, cfg.MasterCheck) {
		cfg.State = ConfigEnabled
		if err := c.store.Tx(ctx, func(tx *sql.Tx) error { return c.store.SaveConfigTx(ctx, tx, &cfg) }); err != nil {
			return false, err
		}
		c.logger.Warn("an interrupted disable left no matching key file; the vault seal stays on")
		return false, nil
	}
	if err := c.store.Tx(ctx, func(tx *sql.Tx) error { return c.store.FinishDisableTx(ctx, tx, cfg) }); err != nil {
		return false, fmt.Errorf("finishing an interrupted disable: %w", err)
	}
	c.logger.Warn("finished an interrupted disable of the vault seal: the key file holds the seal's master")
	return true, nil
}
