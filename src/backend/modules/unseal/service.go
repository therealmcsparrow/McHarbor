// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package unseal

import (
	"context"
	"errors"
	"log/slog"
	"runtime"
	"time"

	clusterc "github.com/therealmcsparrow/mcharbor/core/contracts/cluster"
	"github.com/therealmcsparrow/mcharbor/core/contracts/keyring"
	"github.com/therealmcsparrow/mcharbor/core/dbconfig"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/inapp"
	core "github.com/therealmcsparrow/mcharbor/core/unseal"
)

// kdfWait is the longest a seal operation waits for the node's one operation slot before it answers 429.
var kdfWait = 5 * time.Second

// ConfirmSkipRecovery is the word an operator types to turn the seal on without a recovery key.
const ConfirmSkipRecovery = "SKIP"

// ConfirmReset is the word an operator types to reissue the credentials without the old passphrase.
const ConfirmReset = "RESET"

// ConfirmDisable is the word an operator types to turn the seal off.
const ConfirmDisable = "DISABLE"

// Method names how a node was unsealed; it is recorded in the node row and the audit trail.
const (
	MethodPassphrase = "passphrase"
	MethodRecovery   = "recovery"
	MethodEnable     = "enable"
)

// Service errors; the handler maps each to its code, and none carries secret material.
var (
	errNotEnabled            = errors.New("unseal: the seal is not on")
	errAlreadyEnabled        = errors.New("unseal: the seal is already on")
	errAlreadyUnsealed       = errors.New("unseal: this node is already unsealed")
	errBadCredential         = errors.New("unseal: the credential does not open the seal")
	errBusy                  = errors.New("unseal: the node's operation slot is busy")
	errRingNotLoaded         = errors.New("unseal: no key ring is loaded")
	errRunActive             = errors.New("unseal: a re-encryption run is active")
	errClusterUnsupported    = errors.New("unseal: other live nodes exist")
	errResetDisallowed       = errors.New("unseal: reset without the passphrase is turned off")
	errConfirmRequired       = errors.New("unseal: the confirmation word is missing")
	errKeyMaterialConfigured = errors.New("unseal: ENCRYPTION_KEY is configured on this node")
	errDemo                  = errors.New("unseal: demo mode")
	errInvalidSetting        = errors.New("unseal: invalid setting value")
	errNoCredential          = errors.New("unseal: no credential given")
	errPreviousNotLoaded     = errors.New("unseal: the previous-master envelope exists but its key is not loaded")
	errMasterMismatch        = errors.New("unseal: the master in memory does not match the seal")
)

// lockedError is the lockout refusal; Until is when the next attempt is allowed.
type lockedError struct{ Until time.Time }

func (e *lockedError) Error() string { return "unseal: locked until " + e.Until.Format(time.RFC3339) }

// previousNeededError refuses a change that would lose the previous master while stored values need it.
type previousNeededError struct{ Report keyring.PreviousReport }

func (e *previousNeededError) Error() string { return "unseal: values still need the previous master" }

// Credential is the proof a change or an unseal carries: a passphrase, the recovery key, or for a change
// in share mode the id of the caller's completed share session.
type Credential struct {
	SessionID   string `json:"sessionId,omitempty"`
	Passphrase  string `json:"passphrase,omitempty"`
	RecoveryKey string `json:"recoveryKey,omitempty"`
}

// Deps is what the Service needs; Ring, Cluster and Notify may be nil.
type Deps struct {
	Controller *core.Controller
	Ring       keyring.Ring
	Cluster    clusterc.Provider
	// Driver is the database driver; a shared database gets the master back once on disable.
	Driver string
	// EnvKeyConfigured is whether ENCRYPTION_KEY or ENCRYPTION_KEY_FILE is set on this node.
	EnvKeyConfigured bool
	Demo             func() bool
	// Notify posts the in-app notice every administrator sees (CEO decision 5 for a credential reset).
	Notify func(ctx context.Context, rec inapp.Record) error
	Logger *slog.Logger
}

// Service runs the seal operations of one node: unseal, enable, disable, passphrase, seal, reset.
type Service struct {
	d   Deps
	now func() time.Time
	// writeKeyFile and beforeFinish are test seams around disable's key-file write and its commit.
	shares shareBox
	// lastBeat and lastState belong to RunNode's goroutine.
	lastBeat     time.Time
	lastState    core.State
	writeKeyFile func(dataDir string, key []byte) error
	beforeFinish func() error
}

// NewService returns a Service over d.
func NewService(d Deps) *Service {
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	if d.Demo == nil {
		d.Demo = func() bool { return false }
	}
	return &Service{d: d, now: time.Now, writeKeyFile: encryption.ReplaceKeyFile}
}

func (s *Service) ctl() *core.Controller    { return s.d.Controller }
func (s *Service) store() *core.Store       { return s.d.Controller.Store() }
func (s *Service) enc() *encryption.Service { return s.d.Controller.Encryption() }

// begin takes the node's operation slot (bounded wait and queue, errBusy past them) and then the
// operation lock, in that order, so requests queued behind a lockout cannot all run once it starts.
// The caller re-reads the config after begin.
func (s *Service) begin(ctx context.Context) (func(), error) {
	release, ok := s.ctl().AcquireKDF(ctx, kdfWait)
	if !ok {
		return nil, errBusy
	}
	unlock := s.ctl().Lock()
	return func() {
		unlock()
		release()
	}, nil
}

// Status is what the public status route returns: no ids, no paths, nothing secret.
type Status struct {
	State       string `json:"state"`
	Sealed      bool   `json:"sealed"`
	Enabled     bool   `json:"enabled"`
	Mode        string `json:"mode,omitempty"`
	NodeID      string `json:"nodeId"`
	LockedUntil string `json:"lockedUntil,omitempty"`
	// PairingCode names this sealed process to an administrator on an unsealed node.
	PairingCode string `json:"pairingCode,omitempty"`
	// Shares is the quorum being collected, in share mode.
	Shares *ShareProgress `json:"shares,omitempty"`
}

// Status reports this node's seal state for the unseal page and the banner.
func (s *Service) Status(ctx context.Context) (Status, error) {
	cfg, err := s.store().Config(ctx)
	if err != nil {
		return Status{}, err
	}
	st := Status{State: string(s.ctl().State()), Sealed: s.ctl().Sealed(), Enabled: cfg.Enabled(), NodeID: s.ctl().NodeID()}
	if cfg.Enabled() {
		st.Mode = string(cfg.Mode)
		if st.Shares, err = s.shareStatus(ctx, cfg); err != nil {
			return Status{}, err
		}
		if st.Sealed && s.shared() && cfg.PeerHandover == core.PeerHandoverPairing {
			st.PairingCode = core.PairingCode(s.ctl().NodeKey().Public())
		}
	}
	if cfg.LockedUntil.After(s.now()) {
		st.LockedUntil = cfg.LockedUntil.UTC().Format(time.RFC3339)
	}
	return st, nil
}

// EnvelopeInfo is one credential as the settings panel lists it: never its id or wrapped key.
type EnvelopeInfo struct {
	Kind       string `json:"kind"`
	CreatedAt  string `json:"createdAt"`
	LastUsedAt string `json:"lastUsedAt,omitempty"`
}

// Warnings are the conditions the settings panel tells the operator about.
type Warnings struct {
	KeyMaterialConfigured bool `json:"keyMaterialConfigured"`
	KeyFilePresent        bool `json:"keyFilePresent"`
	CurrentKeyExposed     bool `json:"currentKeyExposed"`
	PreviousMasterHeld    bool `json:"previousMasterHeld"`
	DSNOutsideSeal        bool `json:"dsnOutsideSeal"`
	// AutoUnsealProblem is why this node refused its auto-unseal file at start-up (a fixed key).
	AutoUnsealProblem string `json:"autoUnsealProblem,omitempty"`
	// AutoUnsealUnchecked is a native Windows node, where who can read the file is not checked.
	AutoUnsealUnchecked bool `json:"autoUnsealUnchecked"`
}

// Settings are the two CEO settings of the seal.
type Settings struct {
	PeerHandover           string `json:"peerHandover"`
	ResetWithoutPassphrase string `json:"resetWithoutPassphrase"`
}

// ConfigView is what the settings panel shows (settings.view).
type ConfigView struct {
	State          string          `json:"state"`
	Enabled        bool            `json:"enabled"`
	Mode           string          `json:"mode,omitempty"`
	Since          string          `json:"since"`
	Method         string          `json:"method,omitempty"`
	Envelopes      []EnvelopeInfo  `json:"envelopes"`
	ShareThreshold int             `json:"shareThreshold,omitempty"`
	ShareCount     int             `json:"shareCount,omitempty"`
	AutoUnsealKeys []AutoUnsealKey `json:"autoUnsealKeys"`
	Nodes          []NodeInfo      `json:"nodes"`
	HasRecoveryKey bool            `json:"hasRecoveryKey"`
	Settings       Settings        `json:"settings"`
	Warnings       Warnings        `json:"warnings"`
	FailedAttempts int             `json:"failedAttempts"`
	LockedUntil    string          `json:"lockedUntil,omitempty"`
	MasterSource   string          `json:"masterSource"`
	SharedDatabase bool            `json:"sharedDatabase"`
}

// Config returns the settings panel's view of the seal.
func (s *Service) Config(ctx context.Context) (ConfigView, error) {
	cfg, err := s.store().Config(ctx)
	if err != nil {
		return ConfigView{}, err
	}
	since, method := s.ctl().Since()
	v := ConfigView{
		State: string(s.ctl().State()), Enabled: cfg.Enabled(), Since: since.Format(time.RFC3339), Method: method,
		Envelopes: []EnvelopeInfo{}, AutoUnsealKeys: []AutoUnsealKey{}, FailedAttempts: cfg.FailedAttempts, MasterSource: string(s.ctl().MasterSource()),
		Settings:       Settings{PeerHandover: cfg.PeerHandover, ResetWithoutPassphrase: cfg.ResetWithoutPassphrase},
		SharedDatabase: s.d.Driver != "" && s.d.Driver != "sqlite",
	}
	if cfg.LockedUntil.After(s.now()) {
		v.LockedUntil = cfg.LockedUntil.UTC().Format(time.RFC3339)
	}
	v.Warnings.PreviousMasterHeld = s.enc().HasPreviousMaster()
	if v.Nodes, err = s.nodeInfos(ctx); err != nil {
		return ConfigView{}, err
	}
	if !cfg.Enabled() {
		return v, nil
	}
	v.Mode, v.ShareThreshold, v.ShareCount = string(cfg.Mode), cfg.ShareThreshold, cfg.ShareCount
	envs, err := s.store().Envelopes(ctx, cfg.SealID)
	if err != nil {
		return ConfigView{}, err
	}
	for _, e := range envs {
		if e.Kind == core.KindPreviousMaster {
			continue
		}
		if e.Kind == core.KindAutoFile {
			v.AutoUnsealKeys = append(v.AutoUnsealKeys, AutoUnsealKey{ID: e.ID, Label: e.Label, CreatedAt: e.CreatedAt, LastUsedAt: e.LastUsedAt})
		}
		v.Envelopes = append(v.Envelopes, EnvelopeInfo{Kind: string(e.Kind), CreatedAt: e.CreatedAt, LastUsedAt: e.LastUsedAt})
		v.HasRecoveryKey = v.HasRecoveryKey || e.Kind == core.KindRecovery
	}
	dsnOutside, err := dbconfig.BootSealed(s.ctl().DataDir())
	if err != nil {
		s.d.Logger.Warn("reading database.json for the seal status failed", "error", err)
	}
	v.Warnings.KeyMaterialConfigured = s.ctl().IgnoredMaterial() || s.d.EnvKeyConfigured
	v.Warnings.KeyFilePresent = encryption.KeyFileExists(s.ctl().DataDir())
	v.Warnings.CurrentKeyExposed = s.ctl().CurrentKeyOnDisk()
	v.Warnings.DSNOutsideSeal = dsnOutside
	configured, problem := s.ctl().AutoUnsealState()
	v.Warnings.AutoUnsealProblem = problem
	v.Warnings.AutoUnsealUnchecked = configured && runtime.GOOS == "windows"
	return v, nil
}

// openMaster turns a credential into the master under cfg (read after begin). When counted is true
// (the anonymous route) the lockout is honoured and a wrong credential counts toward it; the
// authenticated route passes false. A typo in a recovery key is refused before Argon2id, uncounted.
func (s *Service) openMaster(ctx context.Context, cfg core.Config, actor string, cred Credential, counted bool) (master []byte, envID, method string, err error) {
	if counted && cfg.LockedUntil.After(s.now()) {
		return nil, "", "", &lockedError{Until: cfg.LockedUntil}
	}
	if cred.SessionID != "" {
		quorumKey, err := s.takeQuorum(ctx, cfg, actor, cred.SessionID)
		if err != nil {
			return nil, "", MethodShares, err
		}
		defer clear(quorumKey)
		master, envID, err = s.openQuorum(ctx, cfg, quorumKey)
		return master, envID, MethodShares, err
	}
	var recovery []byte
	switch {
	case cred.RecoveryKey != "":
		method = MethodRecovery
		if recovery, err = core.ParseRecoveryKey(cred.RecoveryKey); err != nil {
			return nil, "", method, err
		}
		defer clear(recovery)
	case cred.Passphrase != "":
		method = MethodPassphrase
		if _, err := core.NormalizePassphrase(cred.Passphrase, false); err != nil {
			return nil, "", method, err
		}
	default:
		return nil, "", "", errNoCredential
	}

	kind := core.KindPassphrase
	if method == MethodRecovery {
		kind = core.KindRecovery
	}
	env, found, err := s.store().EnvelopeOfKind(ctx, cfg.SealID, kind)
	if err != nil {
		return nil, "", method, err
	}
	if found {
		if method == MethodRecovery {
			master, err = core.OpenEnvelope(env.Envelope, recovery)
		} else {
			master, err = core.OpenPassphraseEnvelope(env.Envelope, cred.Passphrase)
		}
	}
	if !found || errors.Is(err, core.ErrEnvelopeOpen) || (err == nil && !core.VerifyMasterCheck(master, cfg.SealID, cfg.MasterCheck)) {
		clear(master)
		if !counted {
			return nil, "", method, errBadCredential
		}
		return nil, "", method, s.fail(ctx)
	}
	if err != nil {
		return nil, "", method, err
	}
	return master, env.ID, method, nil
}

// failure is a wrong credential with what the lockout now is; LockStarted says this failure began it.
type failure struct {
	LockStarted bool
	Until       time.Time
}

func (f *failure) Error() string { return errBadCredential.Error() }
func (f *failure) Unwrap() error { return errBadCredential }

func (s *Service) fail(ctx context.Context) error {
	cfg, err := s.store().RecordFailure(ctx)
	if err != nil {
		s.d.Logger.Warn("counting a failed seal credential failed", "error", err)
		return errBadCredential
	}
	return &failure{LockStarted: cfg.FailedAttempts == 10, Until: cfg.LockedUntil}
}

// Opened says how the node was unsealed and which envelope opened it, for the audit row.
type Opened struct {
	Method     string
	EnvelopeID string
}

// Unseal opens the seal on this node from the anonymous route: the cluster-wide lockout applies and a
// wrong credential counts. An already-unsealed node answers without looking at the credential.
func (s *Service) Unseal(ctx context.Context, cred Credential) (Opened, error) {
	return s.unseal(ctx, cred, true)
}

// AdminUnseal opens the seal for a signed-in user with seal.manage: password sign-in works while
// sealed, so an anonymous client holding the cluster-wide lockout cannot keep an administrator out.
// It is rate limited per user at the route and audited; failures do not count toward the lockout.
func (s *Service) AdminUnseal(ctx context.Context, cred Credential) (Opened, error) {
	return s.unseal(ctx, cred, false)
}

func (s *Service) unseal(ctx context.Context, cred Credential, counted bool) (Opened, error) {
	cfg, err := s.store().Config(ctx)
	if err != nil {
		return Opened{}, err
	}
	if !cfg.Enabled() {
		return Opened{}, errNotEnabled
	}
	if !s.ctl().Sealed() {
		return Opened{}, errAlreadyUnsealed
	}
	done, err := s.begin(ctx)
	if err != nil {
		return Opened{}, err
	}
	defer done()
	if !s.ctl().Sealed() {
		return Opened{}, errAlreadyUnsealed
	}
	// Re-read under the slot and the lock: a lockout written while this request waited must hold.
	if cfg, err = s.store().Config(ctx); err != nil {
		return Opened{}, err
	}
	master, envID, method, err := s.openMaster(ctx, cfg, "", cred, counted)
	if err != nil {
		return Opened{Method: method}, err
	}
	defer clear(master)
	if err := s.ctl().Install(ctx, master, method); err != nil {
		return Opened{Method: method}, err
	}
	s.shares.reset()
	s.opened(ctx, envID)
	return Opened{Method: method, EnvelopeID: envID}, nil
}
