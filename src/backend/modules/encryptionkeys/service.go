// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package encryptionkeys

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/config"
	"github.com/therealmcsparrow/mcharbor/core/contracts/fingerprints"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/keymaterial"
)

// Audit actions of the encryption routes and the sweep; both are recorded at warning severity.
const (
	// ActionRotate is a data-key rotation an operator asked for.
	ActionRotate = "encryption.rotate"
	// ActionReencrypt is a re-encryption run an operator started, and every run's result.
	ActionReencrypt = "encryption.reencrypt"
)

// Where the master key came from, for the status page.
const (
	MasterSourceEnv     = "env"
	MasterSourceFile    = "file"
	MasterSourceDataDir = "datadir"
)

// ErrPendingSwitch refuses rotation and re-encryption on an install that has not switched to the
// key ring yet: there is no data key to rotate or re-encrypt under.
var ErrPendingSwitch = errors.New("encryptionkeys: switch to the key ring first")

// MasterSourceOf names where cfg's master key came from: a file (the /run/secrets/mcharbor_master_key
// Docker secret, MCHARBOR_MASTER_KEY_FILE or ENCRYPTION_KEY_FILE), ENCRYPTION_KEY, or DATA_DIR.
func MasterSourceOf(cfg *config.Config) string {
	switch {
	case cfg == nil:
		return MasterSourceDataDir
	case cfg.EncryptionKeyOrigin.Kind == keymaterial.KindSecretFile, cfg.EncryptionKeyOrigin.Kind == keymaterial.KindFile:
		return MasterSourceFile
	case cfg.EncryptionKeyOrigin.Kind == keymaterial.KindEnv:
		return MasterSourceEnv
	case strings.TrimSpace(cfg.EncryptionKeyFile) != "":
		return MasterSourceFile
	case strings.TrimSpace(cfg.EncryptionKey) != "":
		return MasterSourceEnv
	}
	return MasterSourceDataDir
}

// ServiceDeps is what the encryption routes read and drive.
type ServiceDeps struct {
	DB       *sql.DB
	Enc      *encryption.Service
	Ring     *Reloader
	Rekeyer  *Rekeyer
	Switcher *Switcher
	// Master changes the master key while the vault seal is off; nil in a build without the seal.
	Master       *MasterChanger
	DataDir      string
	MasterSource string
	// Counters report legacy fingerprints (agent tokens, SCIM bearers); it is read per request because
	// the owning modules register after this one mounts. Nil or empty is a valid state.
	Counters func() []FingerprintCounter
	// Movers move those fingerprints onto the ring HMAC key; read the same way, nil is valid.
	Movers func() []fingerprints.Mover
}

func (s *Service) counters() []FingerprintCounter {
	if s.d.Counters == nil {
		return nil
	}
	return s.d.Counters()
}

// legacyCacheTTL bounds how stale the status page's legacy fingerprint counts may be; counting
// decrypts every agent token, and the page polls every two seconds while a run is active.
const legacyCacheTTL = time.Minute

// Service answers the encryption status and performs rotate, re-encrypt and switch.
type Service struct {
	d     ServiceDeps
	store *Store
	// clock is a test seam; nil means time.Now.
	clock func() time.Time

	legacyMu     sync.Mutex
	legacyAt     time.Time
	legacyCounts map[string]int
}

// NewService returns a Service over d.
func NewService(d ServiceDeps) *Service {
	return &Service{d: d, store: NewStore(d.DB)}
}

func (s *Service) now() time.Time {
	if s.clock != nil {
		return s.clock()
	}
	return time.Now()
}

// legacyFingerprints returns the summed legacy fingerprint counts per column, recounted at most once
// per legacyCacheTTL; Refingerprint drops the cached answer so a move shows at once.
func (s *Service) legacyFingerprints(ctx context.Context) (map[string]int, error) {
	s.legacyMu.Lock()
	defer s.legacyMu.Unlock()
	if s.legacyCounts != nil && s.now().Sub(s.legacyAt) < legacyCacheTTL {
		return maps.Clone(s.legacyCounts), nil
	}
	out := map[string]int{}
	for _, count := range s.counters() {
		counts, err := count(ctx)
		if err != nil {
			return nil, fmt.Errorf("counting legacy fingerprints: %w", err)
		}
		for col, n := range counts {
			out[col] += n
		}
	}
	s.legacyCounts, s.legacyAt = out, s.now()
	return maps.Clone(out), nil
}

// PreviousMasterReport is the status page's previous-master check, for the vault seal: it refuses to
// turn off, and keeps the previous-master envelope, while anything stored still needs that key.
func (s *Service) PreviousMasterReport(ctx context.Context) (PreviousReport, error) {
	legacy, err := s.legacyFingerprints(ctx)
	if err != nil {
		return PreviousReport{}, err
	}
	cached := func(context.Context) (map[string]int, error) { return legacy, nil }
	return NewMasterStatus(s.d.DB, s.d.Enc, s.d.DataDir, cached).PreviousMasterReport(ctx)
}

// Refingerprint runs every registered mover, so fingerprints made with the raw master move onto the
// ring HMAC key, and drops the cached counts; the switch and every finished sweep call it.
func (s *Service) Refingerprint(ctx context.Context) error {
	var errs []error
	if s.d.Movers != nil {
		for _, move := range s.d.Movers() {
			if _, err := move(ctx); err != nil {
				errs = append(errs, err)
			}
		}
	}
	s.legacyMu.Lock()
	s.legacyCounts = nil
	s.legacyMu.Unlock()
	return errors.Join(errs...)
}

// RunStatus is a re-encryption run as the status page and the re-encrypt route show it.
type RunStatus struct {
	ID                string     `json:"id"`
	Status            string     `json:"status"`
	Reason            string     `json:"reason"`
	Total             int64      `json:"total"`
	Done              int64      `json:"done"`
	Failed            int64      `json:"failed"`
	PluginUnconverted int64      `json:"pluginUnconverted"`
	SkippedTables     int64      `json:"skippedTables"`
	StartedAt         time.Time  `json:"startedAt"`
	FinishedAt        *time.Time `json:"finishedAt,omitempty"`
	// FirstFailedColumn is the first table.column whose values this run could not re-encrypt.
	FirstFailedColumn string `json:"firstFailedColumn,omitempty"`
}

func runStatus(r *Run) *RunStatus {
	if r == nil {
		return nil
	}
	return &RunStatus{ID: r.ID, Status: r.Status, Reason: r.Reason, Total: r.Total, Done: r.Done, Failed: r.Failed,
		PluginUnconverted: r.PluginUnconverted, SkippedTables: r.SkippedTables, StartedAt: r.StartedAt, FinishedAt: r.FinishedAt}
}

// PreviousMasterStatus says whether ENCRYPTION_KEY_PREVIOUS is still needed, why, and where.
type PreviousMasterStatus struct {
	Configured bool `json:"configured"`
	// Managed means McHarbor keeps that key itself, sealed under the current one: no variable names it.
	Managed bool     `json:"managed"`
	Needed  bool     `json:"needed"`
	Reasons []string `json:"reasons"`
	// BlockingColumn is the first table.column holding a value only the previous master opens.
	BlockingColumn string `json:"blockingColumn,omitempty"`
	// ReencryptAvailable offers "start re-encryption" next to the v1_values reason.
	ReencryptAvailable bool `json:"reencryptAvailable"`
}

// Status is the whole encryption picture of this node; it never carries key material.
type Status struct {
	RingLoaded         bool                 `json:"ringLoaded"`
	PendingSwitch      bool                 `json:"pendingSwitch"`
	RingReason         string               `json:"ringReason,omitempty"`
	ActiveKid          string               `json:"activeKid,omitempty"`
	Keys               []KeyInfo            `json:"keys"`
	MasterSource       string               `json:"masterSource"`
	RunActive          bool                 `json:"runActive"`
	LatestRun          *RunStatus           `json:"latestRun,omitempty"`
	FailedCount        int64                `json:"failedCount"`
	PluginUnconverted  int64                `json:"pluginUnconverted"`
	LegacyFingerprints map[string]int       `json:"legacyFingerprints"`
	PreviousMaster     PreviousMasterStatus `json:"previousMaster"`
	CanRotate          bool                 `json:"canRotate"`
	CanReencrypt       bool                 `json:"canReencrypt"`
	Switch             *SwitchJob           `json:"switch,omitempty"`
	MasterChange       *MasterChangeStatus  `json:"masterChange"`
}

// Status assembles the status page's view: ring state, keys, the latest run, legacy fingerprints,
// whether the previous master is still needed, and the latest switch job.
func (s *Service) Status(ctx context.Context) (*Status, error) {
	st := &Status{MasterSource: s.d.MasterSource, LegacyFingerprints: map[string]int{}}
	job, err := s.d.Switcher.StoredJob(ctx)
	if err != nil {
		return nil, err
	}
	st.Switch = job
	if st.MasterChange, err = s.d.Master.Status(ctx); err != nil {
		return nil, err
	}
	if s.d.Ring != nil {
		rs := s.d.Ring.State()
		st.RingLoaded, st.RingReason, st.PendingSwitch = rs.Loaded, rs.Reason, s.d.Ring.PendingSwitch()
	} else {
		st.RingLoaded = s.d.Enc.ActiveKid() != ""
	}
	st.ActiveKid = s.d.Enc.ActiveKid()
	keys, err := s.store.KeyInfos(ctx)
	if err != nil {
		return nil, err
	}
	st.Keys = keys
	running, err := s.store.RunningRun(ctx)
	if err != nil {
		return nil, err
	}
	st.RunActive = running != nil
	latest, err := s.store.LatestRun(ctx)
	if err != nil {
		return nil, err
	}
	if st.LatestRun = runStatus(latest); st.LatestRun != nil {
		st.FailedCount, st.PluginUnconverted = latest.Failed, latest.PluginUnconverted
		if st.LatestRun.FirstFailedColumn, err = s.store.firstFailedColumn(ctx, latest.ID); err != nil {
			return nil, err
		}
	}
	legacy, err := s.legacyFingerprints(ctx)
	if err != nil {
		return nil, err
	}
	st.LegacyFingerprints = legacy
	cached := func(context.Context) (map[string]int, error) { return legacy, nil }
	report, err := NewMasterStatus(s.d.DB, s.d.Enc, s.d.DataDir, cached).PreviousMasterReport(ctx)
	if err != nil {
		return nil, fmt.Errorf("checking whether the previous master key is needed: %w", err)
	}
	st.CanReencrypt = st.RingLoaded && !st.RunActive
	st.CanRotate = st.CanReencrypt && !st.PendingSwitch
	st.PreviousMaster = PreviousMasterStatus{
		Configured: s.d.Enc.HasPreviousMaster(), Managed: s.d.Enc.HasPreviousMaster() && !previousFromEnv(), Needed: report.Needed, Reasons: report.Reasons,
		BlockingColumn:     report.BlockingColumn,
		ReencryptAvailable: st.CanReencrypt && slices.Contains(report.Reasons, ReasonPreviousV1Values),
	}
	if st.PreviousMaster.Reasons == nil {
		st.PreviousMaster.Reasons = []string{}
	}
	return st, nil
}

// RotateResult is a committed rotation; Complete is false when a step after the commit failed (the
// ring reload or the run start), which the 30 s reload and the next run catch up on.
type RotateResult struct {
	Kid      string `json:"kid"`
	Complete bool   `json:"complete"`
}

// refuseWithoutRing returns ErrPendingSwitch or encryption.ErrNoRing when there is nothing to act on.
func (s *Service) refuseWithoutRing() error {
	if s.d.Ring != nil && s.d.Ring.PendingSwitch() {
		return ErrPendingSwitch
	}
	if s.d.Enc.ActiveKid() == "" || s.d.Rekeyer == nil {
		return encryption.ErrNoRing
	}
	return nil
}

// Rotate makes a new data key active and starts its run; it refuses while a run is in progress. A
// result with a kid and an error means the rotation committed: report it, never rotate again.
func (s *Service) Rotate(ctx context.Context) (RotateResult, error) {
	if err := s.refuseWithoutRing(); err != nil {
		return RotateResult{}, err
	}
	running, err := s.store.RunningRun(ctx)
	if err != nil {
		return RotateResult{}, err
	}
	if running != nil {
		return RotateResult{}, ErrRunActive
	}
	kid, err := s.d.Rekeyer.RotateDataKey(ctx)
	return RotateResult{Kid: kid, Complete: err == nil}, err
}

// Reencrypt starts a manual run (resume or retry of what earlier runs left).
func (s *Service) Reencrypt(ctx context.Context) (*RunStatus, error) {
	if err := s.refuseWithoutRing(); err != nil {
		return nil, err
	}
	run, err := s.d.Rekeyer.StartRun(ctx, ReasonManual)
	if err != nil {
		return nil, err
	}
	return runStatus(run), nil
}

// Switch starts the operator's switch to the key ring as a job.
func (s *Service) Switch(ctx context.Context, actorUserID string, in SwitchInput) (*SwitchJob, error) {
	return s.d.Switcher.StartSwitch(ctx, actorUserID, in)
}
