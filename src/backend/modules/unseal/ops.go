// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package unseal

import (
	"context"
	"database/sql"
	"encoding/base64"
	"fmt"

	"github.com/therealmcsparrow/mcharbor/core/dbconfig"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/inapp"
	core "github.com/therealmcsparrow/mcharbor/core/unseal"
)

// EnableInput turns the seal on with a passphrase or shares; a recovery key is made unless the operator
// typed ConfirmSkipRecovery.
type EnableInput struct {
	Openers
	SkipRecoveryKey bool   `json:"skipRecoveryKey,omitempty"`
	Confirm         string `json:"confirm,omitempty"`
}

// EnableResult is shown once: the recovery key and the shares, and whether the operator still has key
// material to remove.
type EnableResult struct {
	RecoveryKey           string   `json:"recoveryKey,omitempty"`
	Shares                []string `json:"shares,omitempty"`
	KeyMaterialConfigured bool     `json:"keyMaterialConfigured"`
	KeyFileRemoved        bool     `json:"keyFileRemoved"`
	RotationStarted       bool     `json:"rotationStarted"`
}

func (s *Service) refuseChange() error {
	if s.d.Demo() {
		return errDemo
	}
	return nil
}

// checkPrevious refuses a change that would drop the previous master while stored values need it, and
// fails safe when its envelope is stored but the key is not loaded (then the report sees nothing).
func (s *Service) checkPrevious(ctx context.Context) error {
	present, err := s.ctl().PreviousEnvelopePresent(ctx)
	if err != nil {
		return err
	}
	if present && !s.enc().HasPreviousMaster() {
		return errPreviousNotLoaded
	}
	if s.d.Ring == nil {
		return nil
	}
	report, err := s.d.Ring.PreviousMasterReport(ctx)
	if err != nil {
		return err
	}
	if report.Needed {
		return &previousNeededError{Report: report}
	}
	return nil
}

// Enable turns the seal on: a fresh master M', the ring re-wrapped under it with the envelopes in
// one transaction, the old master kept as the previous-master envelope, the key file removed and the
// data key rotated. Every step before the commit is idempotent, so a crash leaves a bootable install.
func (s *Service) Enable(ctx context.Context, actor string, in EnableInput) (EnableResult, error) {
	if err := s.refuseChange(); err != nil {
		return EnableResult{}, err
	}
	if in.SkipRecoveryKey && in.Confirm != ConfirmSkipRecovery {
		return EnableResult{}, errConfirmRequired
	}
	if err := in.validate(); err != nil {
		return EnableResult{}, err
	}
	done, err := s.begin(ctx)
	if err != nil {
		return EnableResult{}, err
	}
	defer done()
	cfg, err := s.store().Config(ctx)
	if err != nil {
		return EnableResult{}, err
	}
	if cfg.Enabled() || cfg.State == core.ConfigDisabling {
		return EnableResult{}, errAlreadyEnabled
	}
	if s.enc().Sealed() {
		return EnableResult{}, encryption.ErrVaultSealed
	}
	if err := s.readyForNewMaster(ctx); err != nil {
		return EnableResult{}, err
	}
	set, err := s.replaceMaster(ctx, actor, cfg, in.Openers, in.SkipRecoveryKey, nil)
	if err != nil {
		return EnableResult{}, err
	}
	res := EnableResult{RecoveryKey: set.recoveryKey, Shares: set.shares}
	s.ctl().SetEnabled(MethodEnable, set.generation)
	if encryption.KeyFileExists(s.ctl().DataDir()) {
		if err := encryption.RemoveKeyFile(s.ctl().DataDir()); err != nil {
			s.d.Logger.Warn("removing the master key file after enabling the seal failed; the next unseal retries", "error", err)
		} else {
			res.KeyFileRemoved = true
		}
	}
	res.KeyMaterialConfigured = s.d.EnvKeyConfigured
	if _, err := s.d.Ring.RotateDataKey(ctx); err != nil {
		s.d.Logger.Warn("rotating the data key after enabling the seal failed; rotate it from Settings, Security", "error", err)
	} else {
		res.RotationStarted = true
	}
	return res, nil
}

// requireUnsealedEnabled loads the config and refuses unless the seal is on (or mid-disable) and this
// node holds the master.
func (s *Service) requireUnsealedEnabled(ctx context.Context) (core.Config, error) {
	cfg, err := s.store().Config(ctx)
	if err != nil {
		return core.Config{}, err
	}
	if !cfg.Enabled() && cfg.State != core.ConfigDisabling {
		return core.Config{}, errNotEnabled
	}
	if s.enc().Sealed() {
		return core.Config{}, encryption.ErrVaultSealed
	}
	return cfg, nil
}

// DisableInput turns the seal off; it needs a credential and the typed confirmation.
type DisableInput struct {
	Credential
	Confirm string `json:"confirm"`
}

// DisableResult carries the master once, base64, on a shared database, for ENCRYPTION_KEY_FILE on
// every other node; on SQLite it is empty because the key file next to the database is enough.
type DisableResult struct {
	MasterKey string `json:"masterKey,omitempty"`
}

// Disable turns the seal off without stranding data: it refuses while values still need the previous
// master (or its envelope is stored but not loaded), keeps that envelope for the next boot, and marks
// the seal "disabling" before the key file is written, so an interrupted disable is finished (or rolled
// back) at boot instead of leaving a sealed-looking install with its master in the data dir.
func (s *Service) Disable(ctx context.Context, actor string, in DisableInput) (DisableResult, error) {
	if err := s.refuseChange(); err != nil {
		return DisableResult{}, err
	}
	if in.Confirm != ConfirmDisable {
		return DisableResult{}, errConfirmRequired
	}
	if s.d.EnvKeyConfigured {
		return DisableResult{}, errKeyMaterialConfigured
	}
	done, err := s.begin(ctx)
	if err != nil {
		return DisableResult{}, err
	}
	defer done()
	cfg, err := s.requireUnsealedEnabled(ctx)
	if err != nil {
		return DisableResult{}, err
	}
	master, _, _, err := s.openMaster(ctx, cfg, actor, in.Credential, true)
	if err != nil {
		return DisableResult{}, err
	}
	defer clear(master)
	if err := s.checkPrevious(ctx); err != nil {
		return DisableResult{}, err
	}

	cfg.State = core.ConfigDisabling
	if err := s.store().Tx(ctx, func(tx *sql.Tx) error { return s.store().SaveConfigTx(ctx, tx, &cfg) }); err != nil {
		return DisableResult{}, err
	}
	if err := s.writeKeyFile(s.ctl().DataDir(), master); err != nil {
		cfg.State = core.ConfigEnabled
		if rerr := s.store().Tx(ctx, func(tx *sql.Tx) error { return s.store().SaveConfigTx(ctx, tx, &cfg) }); rerr != nil {
			s.d.Logger.Error("rolling back an interrupted disable failed; the next start resolves it", "error", rerr)
		}
		return DisableResult{}, fmt.Errorf("writing the master key file: %w", err)
	}
	err = s.store().Tx(ctx, func(tx *sql.Tx) error {
		if s.beforeFinish != nil {
			if err := s.beforeFinish(); err != nil {
				return err
			}
		}
		return s.store().FinishDisableTx(ctx, tx, cfg)
	})
	if err != nil {
		// The key file holds the seal's own master and the state says disabling: the next start
		// finishes the disable, and a retry of this request does too.
		return DisableResult{}, fmt.Errorf("committing the disable: %w", err)
	}
	s.shares.reset()
	s.ctl().SetDisabled()
	if err := dbconfig.ConvertToMaster(s.ctl().DataDir(), s.enc()); err != nil {
		s.d.Logger.Warn("moving database.json back to the master key failed; the next start finishes it", "error", err)
	}
	var res DisableResult
	if s.d.Driver != "" && s.d.Driver != "sqlite" {
		res.MasterKey = base64.StdEncoding.EncodeToString(master)
	}
	return res, nil
}

// PrunePreviousMaster deletes the previous-master envelope once nothing stored needs that key; it
// never deletes it while the key is not loaded, because then the report cannot see what needs it.
func (s *Service) PrunePreviousMaster(ctx context.Context) error {
	done, err := s.begin(ctx)
	if err != nil {
		return err
	}
	defer done()
	env, ok, err := s.store().EnvelopeOfAnySeal(ctx, core.KindPreviousMaster)
	if err != nil || !ok || !s.enc().HasPreviousMaster() || s.d.Ring == nil {
		return err
	}
	report, err := s.d.Ring.PreviousMasterReport(ctx)
	if err != nil || report.Needed {
		return err
	}
	if err := s.store().DeleteEnvelopeByID(ctx, env.ID); err != nil {
		return err
	}
	s.d.Logger.Info("the master key from before the seal is no longer needed; its envelope was deleted")
	return nil
}

// PassphraseInput replaces the passphrase; the current credential proves the caller may.
type PassphraseInput struct {
	Credential
	NewPassphrase string `json:"newPassphrase"`
}

// ChangePassphrase replaces the passphrase envelope; the master does not change.
func (s *Service) ChangePassphrase(ctx context.Context, actor string, in PassphraseInput) error {
	if err := s.refuseChange(); err != nil {
		return err
	}
	if _, err := core.NormalizePassphrase(in.NewPassphrase, true); err != nil {
		return err
	}
	done, err := s.begin(ctx)
	if err != nil {
		return err
	}
	defer done()
	cfg, err := s.requireUnsealedEnabled(ctx)
	if err != nil {
		return err
	}
	master, _, _, err := s.openMaster(ctx, cfg, actor, in.Credential, true)
	if err != nil {
		return err
	}
	defer clear(master)
	if cfg.Mode != core.ModePassphrase {
		return errWrongMode
	}
	env, err := core.NewPassphraseEnvelope(cfg.SealID, core.NewID(), in.NewPassphrase, master)
	if err != nil {
		return err
	}
	return s.store().Tx(ctx, func(tx *sql.Tx) error {
		if err := s.store().DeleteEnvelopesTx(ctx, tx, cfg.SealID, core.KindPassphrase); err != nil {
			return err
		}
		if err := s.store().InsertEnvelopeTx(ctx, tx, env, "", actor); err != nil {
			return err
		}
		return s.store().SaveConfigTx(ctx, tx, &cfg)
	})
}

// SealNow drops the master on this node; every secret-needing action then refuses until an unseal.
func (s *Service) SealNow(ctx context.Context) error {
	if err := s.refuseChange(); err != nil {
		return err
	}
	done, err := s.begin(ctx)
	if err != nil {
		return err
	}
	defer done()
	cfg, err := s.requireUnsealedEnabled(ctx)
	if err != nil {
		return err
	}
	err = s.store().Tx(ctx, func(tx *sql.Tx) error {
		cfg.SealGeneration++
		return s.store().SaveConfigTx(ctx, tx, &cfg)
	})
	if err != nil {
		return err
	}
	s.shares.reset()
	s.ctl().Seal(ctx, "manual")
	return nil
}

// ResetInput reissues the passphrase and the recovery key for the master in memory.
type ResetInput struct {
	NewPassphrase string `json:"newPassphrase"`
	Confirm       string `json:"confirm"`
}

// ResetResult is the new recovery key, shown once.
type ResetResult struct {
	RecoveryKey string `json:"recoveryKey"`
}

// ResetCredentials reissues the passphrase and recovery key without the old passphrase, from the
// master this unsealed node holds, and notifies every administrator (CEO decision 5); it is the
// recovery for a lost passphrase and can be turned off.
func (s *Service) ResetCredentials(ctx context.Context, actor, actorName string, in ResetInput) (ResetResult, error) {
	if err := s.refuseChange(); err != nil {
		return ResetResult{}, err
	}
	if in.Confirm != ConfirmReset {
		return ResetResult{}, errConfirmRequired
	}
	if _, err := core.NormalizePassphrase(in.NewPassphrase, true); err != nil {
		return ResetResult{}, err
	}
	done, err := s.begin(ctx)
	if err != nil {
		return ResetResult{}, err
	}
	defer done()
	cfg, err := s.requireUnsealedEnabled(ctx)
	if err != nil {
		return ResetResult{}, err
	}
	if cfg.ResetWithoutPassphrase != core.ResetAllowed {
		return ResetResult{}, errResetDisallowed
	}
	master := s.enc().KeyMaterial()
	defer clear(master)
	if !core.VerifyMasterCheck(master, cfg.SealID, cfg.MasterCheck) {
		return ResetResult{}, errMasterMismatch
	}
	passEnv, err := core.NewPassphraseEnvelope(cfg.SealID, core.NewID(), in.NewPassphrase, master)
	if err != nil {
		return ResetResult{}, err
	}
	raw, text, err := core.NewRecoveryKey()
	if err != nil {
		return ResetResult{}, err
	}
	recEnv, err := core.SealEnvelope(cfg.SealID, core.NewID(), core.KindRecovery, raw, master)
	clear(raw)
	if err != nil {
		return ResetResult{}, err
	}
	err = s.store().Tx(ctx, func(tx *sql.Tx) error {
		if err := s.store().DeleteEnvelopesTx(ctx, tx, cfg.SealID, core.KindPassphrase, core.KindShamir, core.KindRecovery); err != nil {
			return err
		}
		cfg.Mode, cfg.ShareThreshold, cfg.ShareCount, cfg.ShareVerifiers = core.ModePassphrase, 0, 0, nil
		if err := s.store().SaveConfigTx(ctx, tx, &cfg); err != nil {
			return err
		}
		for _, e := range []core.Envelope{passEnv, recEnv} {
			if err := s.store().InsertEnvelopeTx(ctx, tx, e, "", actor); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return ResetResult{}, err
	}
	s.shares.reset()
	s.notifyReset(ctx, actorName)
	return ResetResult{RecoveryKey: text}, nil
}

// notifyReset posts the error-level in-app notice; it needs no secret, so it is delivered at once.
func (s *Service) notifyReset(ctx context.Context, actorName string) {
	if s.d.Notify == nil {
		return
	}
	if actorName == "" {
		actorName = "an administrator"
	}
	err := s.d.Notify(ctx, inapp.Record{
		Level:      "error",
		Title:      "Vault seal credentials reset",
		Message:    actorName + " reset the vault seal passphrase and recovery key without the old passphrase. The old passphrase and recovery key no longer work.",
		Action:     core.ActionCredentialsReset,
		EntityType: "seal",
		EntityID:   core.ConfigRowID,
	})
	if err != nil {
		s.d.Logger.Error("notifying administrators of the seal credential reset failed", "error", err)
	}
}

// SettingsInput changes the seal settings; while the seal is on it needs the same credential as disable.
type SettingsInput struct {
	Credential
	PeerHandover           string `json:"peerHandover"`
	ResetWithoutPassphrase string `json:"resetWithoutPassphrase"`
}

// UpdateSettings stores peer_handover and reset_without_passphrase.
func (s *Service) UpdateSettings(ctx context.Context, actor string, in SettingsInput) (Settings, error) {
	if err := s.refuseChange(); err != nil {
		return Settings{}, err
	}
	if in.PeerHandover != core.PeerHandoverAutomatic && in.PeerHandover != core.PeerHandoverPairing {
		return Settings{}, errInvalidSetting
	}
	if in.ResetWithoutPassphrase != core.ResetAllowed && in.ResetWithoutPassphrase != core.ResetDisallowed {
		return Settings{}, errInvalidSetting
	}
	done, err := s.begin(ctx)
	if err != nil {
		return Settings{}, err
	}
	defer done()
	cfg, err := s.store().Config(ctx)
	if err != nil {
		return Settings{}, err
	}
	if cfg.Enabled() || cfg.State == core.ConfigDisabling {
		if s.enc().Sealed() {
			return Settings{}, encryption.ErrVaultSealed
		}
		master, _, _, err := s.openMaster(ctx, cfg, actor, in.Credential, true)
		if err != nil {
			return Settings{}, err
		}
		clear(master)
	}
	cfg.PeerHandover, cfg.ResetWithoutPassphrase = in.PeerHandover, in.ResetWithoutPassphrase
	if err := s.store().Tx(ctx, func(tx *sql.Tx) error { return s.store().SaveConfigTx(ctx, tx, &cfg) }); err != nil {
		return Settings{}, err
	}
	return Settings{PeerHandover: cfg.PeerHandover, ResetWithoutPassphrase: cfg.ResetWithoutPassphrase}, nil
}
