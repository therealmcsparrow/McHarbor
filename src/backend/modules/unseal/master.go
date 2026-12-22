// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package unseal

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/dbconfig"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
	core "github.com/therealmcsparrow/mcharbor/core/unseal"
)

// errWrongMode refuses a passphrase change while shares open the seal; a reshare switches the mode.
var errWrongMode = errors.New("unseal: the seal is not in passphrase mode")

// maxAutoKeys bounds the auto-unseal keys of one seal: one per node with room to replace them.
const maxAutoKeys = 20

// maxAutoLabel bounds the name an operator gives an auto-unseal key.
const maxAutoLabel = 80

// errAutoKeyLimit refuses another auto-unseal key past maxAutoKeys, or one without a usable name.
var errAutoKeyLimit = errors.New("unseal: too many auto-unseal keys, or an unusable name")

// errAutoKeyNotFound is an auto-unseal key id the current seal does not have.
var errAutoKeyNotFound = errors.New("unseal: no such auto-unseal key")

// Openers says what people open the seal with: one passphrase, or ShareThreshold of ShareCount shares.
type Openers struct {
	Mode           core.Mode `json:"mode,omitempty"`
	Passphrase     string    `json:"passphrase,omitempty"`
	ShareThreshold int       `json:"shareThreshold,omitempty"`
	ShareCount     int       `json:"shareCount,omitempty"`
}

func (o Openers) shamir() bool { return o.Mode == core.ModeShamir }

func (o Openers) validate() error {
	switch o.Mode {
	case "", core.ModePassphrase:
		_, err := core.NormalizePassphrase(o.Passphrase, true)
		return err
	case core.ModeShamir:
		if o.ShareThreshold < core.MinShares || o.ShareThreshold > o.ShareCount || o.ShareCount > core.MaxShares {
			return core.ErrShareLimits
		}
		return nil
	default:
		return errInvalidSetting
	}
}

// openerSet is freshly made credentials: envelopes to store and what is shown once.
type openerSet struct {
	envs        []core.Envelope
	labels      map[string]string
	shares      []string
	recoveryKey string
	autoFiles   []AutoUnsealKey
	verifiers   []string
	// generation is the seal generation the new master was committed with.
	generation int64
}

// sealOpeners wraps master for o under sealID and records the mode in cfg.
func sealOpeners(set *openerSet, cfg *core.Config, sealID string, master []byte, o Openers) error {
	if !o.shamir() {
		env, err := core.NewPassphraseEnvelope(sealID, core.NewID(), o.Passphrase, master)
		if err != nil {
			return err
		}
		set.envs = append(set.envs, env)
		cfg.Mode, cfg.ShareThreshold, cfg.ShareCount, cfg.ShareVerifiers = core.ModePassphrase, 0, 0, nil
		return nil
	}
	quorumKey, err := core.RandomKey()
	if err != nil {
		return err
	}
	defer clear(quorumKey)
	shares, err := core.SplitKey(quorumKey, o.ShareThreshold, o.ShareCount)
	if err != nil {
		return err
	}
	for _, sh := range shares {
		text, err := core.FormatShare(sealID, sh)
		if err != nil {
			return err
		}
		set.shares = append(set.shares, text)
		set.verifiers = append(set.verifiers, core.ShareVerifier(sealID, sh))
		clear(sh.Value)
	}
	env, err := core.SealEnvelope(sealID, core.NewID(), core.KindShamir, quorumKey, master)
	if err != nil {
		return err
	}
	set.envs = append(set.envs, env)
	cfg.Mode, cfg.ShareThreshold, cfg.ShareCount, cfg.ShareVerifiers = core.ModeShamir, o.ShareThreshold, o.ShareCount, set.verifiers
	return nil
}

func sealRecovery(set *openerSet, sealID string, master []byte) error {
	raw, text, err := core.NewRecoveryKey()
	if err != nil {
		return err
	}
	defer clear(raw)
	env, err := core.SealEnvelope(sealID, core.NewID(), core.KindRecovery, raw, master)
	if err != nil {
		return err
	}
	set.envs, set.recoveryKey = append(set.envs, env), text
	return nil
}

func sealAutoKey(set *openerSet, sealID, label string, master []byte) error {
	key, err := core.RandomKey()
	if err != nil {
		return err
	}
	defer clear(key)
	env, err := core.SealEnvelope(sealID, core.NewID(), core.KindAutoFile, key, master)
	if err != nil {
		return err
	}
	content, err := core.FormatAutoUnsealFile(sealID, env.ID, key)
	if err != nil {
		return err
	}
	set.envs = append(set.envs, env)
	set.labels[env.ID] = label
	set.autoFiles = append(set.autoFiles, AutoUnsealKey{ID: env.ID, Label: label, FileContent: content})
	return nil
}

// replaceMaster puts the install under a new random master with new credentials: the first one when the
// seal is turned on, a fresh one on a rekey. The database changes in one transaction, so a crash leaves
// either the old seal or the whole new one. The caller holds the operation lock and has checked that
// nothing still needs an older previous master.
func (s *Service) replaceMaster(ctx context.Context, actor string, cfg core.Config, o Openers, skipRecovery bool, autoLabels []string) (openerSet, error) {
	oldMaster := s.enc().KeyMaterial()
	defer clear(oldMaster)
	newMaster, err := core.RandomKey()
	if err != nil {
		return openerSet{}, err
	}
	defer clear(newMaster)
	sealID := core.NewID()
	set := openerSet{labels: map[string]string{}}
	if err := sealOpeners(&set, &cfg, sealID, newMaster, o); err != nil {
		return openerSet{}, err
	}
	previous, err := core.SealPreviousMaster(sealID, core.NewID(), newMaster, oldMaster)
	if err != nil {
		return openerSet{}, err
	}
	set.envs = append(set.envs, previous)
	if !skipRecovery {
		if err := sealRecovery(&set, sealID, newMaster); err != nil {
			return openerSet{}, err
		}
	}
	for _, label := range autoLabels {
		if err := sealAutoKey(&set, sealID, label, newMaster); err != nil {
			return openerSet{}, err
		}
	}
	check, err := core.MasterCheck(newMaster, sealID)
	if err != nil {
		return openerSet{}, err
	}
	if err := dbconfig.ConvertToBoot(s.ctl().DataDir(), s.enc()); err != nil {
		return openerSet{}, fmt.Errorf("sealing database.json with the boot key: %w", err)
	}
	keys, err := s.d.Ring.Keys(ctx)
	if err != nil {
		return openerSet{}, err
	}
	next := encryption.NewSealed()
	if err := next.InstallMaster(newMaster); err != nil {
		return openerSet{}, err
	}
	rewrapped, err := next.RewrapAll(keys, oldMaster)
	if err != nil {
		return openerSet{}, fmt.Errorf("re-wrapping the key ring: %w", err)
	}
	old := make(map[string]string, len(keys))
	for _, k := range keys {
		old[k.Kid] = k.Wrapped
	}
	err = s.store().Tx(ctx, func(tx *sql.Tx) error {
		if err := s.d.Ring.RewrapTx(ctx, tx, old, rewrapped); err != nil {
			return err
		}
		if err := s.store().DeleteEnvelopesTx(ctx, tx, ""); err != nil {
			return err
		}
		for _, e := range set.envs {
			if err := s.store().InsertEnvelopeTx(ctx, tx, e, set.labels[e.ID], actor); err != nil {
				return err
			}
		}
		cfg.State, cfg.SealID, cfg.MasterCheck = core.ConfigEnabled, sealID, check
		cfg.SealGeneration++
		cfg.FailedAttempts, cfg.LockedUntil = 0, time.Time{}
		return s.store().SaveConfigTx(ctx, tx, &cfg)
	})
	if err != nil {
		return openerSet{}, err
	}

	set.generation = cfg.SealGeneration

	// Committed: the database now only opens with the new master. Install it on this node.
	if err := s.enc().InstallMaster(newMaster); err != nil {
		return openerSet{}, err
	}
	if err := s.enc().SetPreviousMaster(oldMaster); err != nil {
		s.d.Logger.Warn("keeping the previous master in memory failed; it stays in its envelope", "error", err)
	}
	if err := s.d.Ring.Reload(ctx); err != nil {
		s.d.Logger.Warn("reloading the key ring under the new master failed; the 30 s reload retries", "error", err)
	}
	return set, nil
}

// readyForNewMaster refuses a master change the ring, a running sweep, a live peer or values still
// sealed under an older master would not survive.
func (s *Service) readyForNewMaster(ctx context.Context) error {
	if s.d.Ring == nil || !s.d.Ring.Loaded() {
		return errRingNotLoaded
	}
	if active, err := s.d.Ring.RunActive(ctx); err != nil {
		return err
	} else if active {
		return errRunActive
	}
	if err := s.peersReady(ctx); err != nil {
		return err
	}
	// The new previous-master envelope holds only the current master; an older one still needed would be lost.
	return s.checkPrevious(ctx)
}

// RekeyInput replaces the master and every credential; the current credential proves the caller may.
// KeepDataKey skips the data-key rotation that makes an old database copy useless with an old credential.
type RekeyInput struct {
	Credential
	New             Openers `json:"new"`
	SkipRecoveryKey bool    `json:"skipRecoveryKey,omitempty"`
	KeepDataKey     bool    `json:"keepDataKey,omitempty"`
	Confirm         string  `json:"confirm"`
}

// NewCredentials is shown once: whatever a rekey or a reshare made.
type NewCredentials struct {
	RecoveryKey     string          `json:"recoveryKey,omitempty"`
	Shares          []string        `json:"shares,omitempty"`
	AutoUnsealKeys  []AutoUnsealKey `json:"autoUnsealKeys,omitempty"`
	RotationStarted bool            `json:"rotationStarted"`
}

// ConfirmRekey is the word an operator types to replace the master key and every credential.
const ConfirmRekey = "REKEY"

// Rekey is the answer to "an old credential and a database copy may have leaked": a new master, new
// credentials for everyone (each auto-unseal key gets new file content), and a new data key.
func (s *Service) Rekey(ctx context.Context, actor string, in RekeyInput) (NewCredentials, error) {
	if err := s.refuseChange(); err != nil {
		return NewCredentials{}, err
	}
	if in.Confirm != ConfirmRekey {
		return NewCredentials{}, errConfirmRequired
	}
	if err := in.New.validate(); err != nil {
		return NewCredentials{}, err
	}
	done, err := s.begin(ctx)
	if err != nil {
		return NewCredentials{}, err
	}
	defer done()
	cfg, err := s.requireUnsealedEnabled(ctx)
	if err != nil {
		return NewCredentials{}, err
	}
	if cfg.State == core.ConfigDisabling {
		return NewCredentials{}, errNotEnabled
	}
	if err := s.readyForNewMaster(ctx); err != nil {
		return NewCredentials{}, err
	}
	master, _, _, err := s.openMaster(ctx, cfg, actor, in.Credential, true)
	if err != nil {
		return NewCredentials{}, err
	}
	clear(master)
	envs, err := s.store().Envelopes(ctx, cfg.SealID)
	if err != nil {
		return NewCredentials{}, err
	}
	var labels []string
	for _, e := range envs {
		if e.Kind == core.KindAutoFile {
			labels = append(labels, e.Label)
		}
	}
	set, err := s.replaceMaster(ctx, actor, cfg, in.New, in.SkipRecoveryKey, labels)
	if err != nil {
		return NewCredentials{}, err
	}
	s.shares.reset()
	s.ctl().SetEnabled(MethodRekey, set.generation)
	out := NewCredentials{RecoveryKey: set.recoveryKey, Shares: set.shares, AutoUnsealKeys: set.autoFiles}
	if in.KeepDataKey {
		return out, nil
	}
	if _, err := s.d.Ring.RotateDataKey(ctx); err != nil {
		s.d.Logger.Warn("rotating the data key after the rekey failed; rotate it from Settings, Security", "error", err)
	} else {
		out.RotationStarted = true
	}
	return out, nil
}

// ReshareInput replaces the shares, or switches between shares and a passphrase; the master stays.
type ReshareInput struct {
	Credential
	New Openers `json:"new"`
}

// Reshare voids every existing share (or the passphrase) and makes the new openers; the recovery key and
// the auto-unseal keys stay valid.
func (s *Service) Reshare(ctx context.Context, actor string, in ReshareInput) (NewCredentials, error) {
	if err := s.refuseChange(); err != nil {
		return NewCredentials{}, err
	}
	if err := in.New.validate(); err != nil {
		return NewCredentials{}, err
	}
	done, err := s.begin(ctx)
	if err != nil {
		return NewCredentials{}, err
	}
	defer done()
	cfg, err := s.requireUnsealedEnabled(ctx)
	if err != nil {
		return NewCredentials{}, err
	}
	master, _, _, err := s.openMaster(ctx, cfg, actor, in.Credential, true)
	if err != nil {
		return NewCredentials{}, err
	}
	defer clear(master)
	set := openerSet{labels: map[string]string{}}
	if err := sealOpeners(&set, &cfg, cfg.SealID, master, in.New); err != nil {
		return NewCredentials{}, err
	}
	err = s.store().Tx(ctx, func(tx *sql.Tx) error {
		if err := s.store().DeleteEnvelopesTx(ctx, tx, cfg.SealID, core.KindPassphrase, core.KindShamir); err != nil {
			return err
		}
		for _, e := range set.envs {
			if err := s.store().InsertEnvelopeTx(ctx, tx, e, "", actor); err != nil {
				return err
			}
		}
		return s.store().SaveConfigTx(ctx, tx, &cfg)
	})
	if err != nil {
		return NewCredentials{}, err
	}
	s.shares.reset()
	return NewCredentials{Shares: set.shares}, nil
}

// AutoUnsealKey is one auto-unseal key; FileContent is set only in the answer that made it.
type AutoUnsealKey struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	CreatedAt   string `json:"createdAt,omitempty"`
	LastUsedAt  string `json:"lastUsedAt,omitempty"`
	FileContent string `json:"fileContent,omitempty"`
}

// AutoUnsealInput makes one auto-unseal key; the credential proves the caller may add a way in.
type AutoUnsealInput struct {
	Credential
	Label string `json:"label"`
}

// CreateAutoUnseal adds an auto-unseal key and returns its file content once.
func (s *Service) CreateAutoUnseal(ctx context.Context, actor string, in AutoUnsealInput) (AutoUnsealKey, error) {
	if err := s.refuseChange(); err != nil {
		return AutoUnsealKey{}, err
	}
	label, ok := cleanLabel(in.Label)
	if !ok {
		return AutoUnsealKey{}, errAutoKeyLimit
	}
	done, err := s.begin(ctx)
	if err != nil {
		return AutoUnsealKey{}, err
	}
	defer done()
	cfg, err := s.requireUnsealedEnabled(ctx)
	if err != nil {
		return AutoUnsealKey{}, err
	}
	envs, err := s.store().Envelopes(ctx, cfg.SealID)
	if err != nil {
		return AutoUnsealKey{}, err
	}
	n := 0
	for _, e := range envs {
		if e.Kind == core.KindAutoFile {
			n++
		}
	}
	if n >= maxAutoKeys {
		return AutoUnsealKey{}, errAutoKeyLimit
	}
	master, _, _, err := s.openMaster(ctx, cfg, actor, in.Credential, true)
	if err != nil {
		return AutoUnsealKey{}, err
	}
	defer clear(master)
	set := openerSet{labels: map[string]string{}}
	if err := sealAutoKey(&set, cfg.SealID, label, master); err != nil {
		return AutoUnsealKey{}, err
	}
	err = s.store().Tx(ctx, func(tx *sql.Tx) error {
		if err := s.store().InsertEnvelopeTx(ctx, tx, set.envs[0], label, actor); err != nil {
			return err
		}
		return s.store().SaveConfigTx(ctx, tx, &cfg)
	})
	if err != nil {
		return AutoUnsealKey{}, err
	}
	return set.autoFiles[0], nil
}

// RevokeAutoUnseal deletes one auto-unseal key. It needs no credential: it only takes a way in away.
func (s *Service) RevokeAutoUnseal(ctx context.Context, id string) (string, error) {
	if err := s.refuseChange(); err != nil {
		return "", err
	}
	done, err := s.begin(ctx)
	if err != nil {
		return "", err
	}
	defer done()
	cfg, err := s.store().Config(ctx)
	if err != nil {
		return "", err
	}
	if !cfg.Enabled() {
		return "", errNotEnabled
	}
	envs, err := s.store().Envelopes(ctx, cfg.SealID)
	if err != nil {
		return "", err
	}
	for _, e := range envs {
		if e.ID == id && e.Kind == core.KindAutoFile {
			return e.Label, s.store().DeleteEnvelopeByID(ctx, id)
		}
	}
	return "", errAutoKeyNotFound
}
