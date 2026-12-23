// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package encryptionkeys

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/rs/xid"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	ibc "github.com/therealmcsparrow/mcharbor/core/contracts/instancebackup"
	"github.com/therealmcsparrow/mcharbor/core/redact"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// ActionSwitch is the audit action of the operator's switch to the key ring; it is recorded at
// warning severity when no backup was taken, since a downgrade then has no way back.
const ActionSwitch = "encryption.switch"

// BackupNote names the instance backup the switch takes, so the operator finds it in the export list.
const BackupNote = "pre-key-ring upgrade"

// switchTimeout bounds one switch job: an instance backup of a large install takes a while, and
// the job must still end so a wedged export cannot hold the switch forever.
const switchTimeout = 6 * time.Hour

// ErrAlreadySwitched means a key ring already exists (this node or another created it); nothing was
// changed, and this node now holds that ring.
var ErrAlreadySwitched = errors.New("encryptionkeys: the key ring already exists")

// ErrNotPendingSwitch means this node is not waiting for the switch, most often because the cluster
// key check refused its master key; creating a ring under that key would wrap it with the wrong one.
var ErrNotPendingSwitch = errors.New("encryptionkeys: this node is not waiting for the switch to the key ring")

// ErrBackupUnavailable means a backup was asked for and no instance-backup provider is running.
var ErrBackupUnavailable = errors.New("encryptionkeys: instance backup is not available")

// ErrSwitchRunning refuses a second switch while this node's switch job is still running.
var ErrSwitchRunning = errors.New("encryptionkeys: a switch to the key ring is already running")

// Switch job states; SwitchCopying means the ring exists and the backup is being copied off the host.
const (
	SwitchRunning = "running"
	SwitchCopying = "copying"
	SwitchDone    = "done"
	SwitchFailed  = "failed"
)

// ActionSwitchBackupCopy is the audit action of the pre-switch backup's off-site copy, written once the
// copy step finishes; the switch itself is audited as ActionSwitch when the ring is created.
const ActionSwitchBackupCopy = "encryption.switch_backup_copy"

// SwitchInput is the operator's choice: back up first or not, and the passphrase that seals the
// backup when no instance-backup schedule has a usable stored key.
type SwitchInput struct {
	WithBackup bool   `json:"withBackup"`
	Passphrase string `json:"passphrase,omitempty"`
}

// SwitchJob is this node's switch as the status page reports it. It never holds the passphrase.
type SwitchJob struct {
	ID         string `json:"id"`
	Status     string `json:"status"`
	WithBackup bool   `json:"withBackup"`
	BackupID   string `json:"backupId,omitempty"`
	// AlreadySwitched means another node created the ring first; this node now uses that ring.
	AlreadySwitched bool `json:"alreadySwitched,omitempty"`
	// BackupNotPreSwitch means the ring appeared while this node's backup ran, so the backup may
	// already hold values in the new format and is not a guaranteed pre-switch copy.
	BackupNotPreSwitch bool `json:"backupNotPreSwitch,omitempty"`
	// Copies is the backup's outcome per storage location; a failed copy never failed the switch.
	Copies []ibc.LocationCopy `json:"copies,omitempty"`
	// KeptLocal means the backup has no storage location to go to and stays on this host only.
	KeptLocal  bool       `json:"keptLocal,omitempty"`
	Code       string     `json:"code,omitempty"`
	StartedAt  time.Time  `json:"startedAt"`
	FinishedAt *time.Time `json:"finishedAt,omitempty"`
}

// Switcher performs the operator's switch of an existing install to the key ring.
type Switcher struct {
	ring    *Reloader
	rekeyer *Rekeyer
	app     *router.AppDeps
	backup  ibc.PreUpgrade
	// mu serialises switches on this node, so two clicks never take two backups.
	mu sync.Mutex
	// onSwitched runs after this node created the ring; the module moves the fingerprints the node made
	// with the raw master onto the ring HMAC key there, so the legacy counter clears without a restart.
	onSwitched func(ctx context.Context)

	jobMu sync.Mutex
	job   *SwitchJob
	// cancelJob cancels the running job's context; Stop calls it so shutdown never waits on a backup.
	cancelJob context.CancelFunc
	stopped   bool
	wg        sync.WaitGroup
}

// NewSwitcher returns a Switcher over ring; backup may be nil (no instance-backup module), which
// only refuses a switch that asks for a backup.
func NewSwitcher(ring *Reloader, rekeyer *Rekeyer, app *router.AppDeps, backup ibc.PreUpgrade) *Switcher {
	return &Switcher{ring: ring, rekeyer: rekeyer, app: app, backup: backup}
}

// SwitchToKeyRing creates the first ring on an install waiting in pending_switch. With withBackup an
// instance backup (sealed with passphrase when given) is taken first and the ring is created only
// when the local export succeeded; a failed backup changes nothing. The off-site copy is a later step
// (CopyBackupOffsite). It returns the backup; a lost cluster race is ErrAlreadySwitched, with a backup taken before the loss.
func (s *Switcher) SwitchToKeyRing(ctx context.Context, actorUserID string, withBackup bool, passphrase string) (ibc.UpgradeBackup, error) {
	if s == nil || s.ring == nil {
		return ibc.UpgradeBackup{}, fmt.Errorf("%w: no key ring", ErrNotPendingSwitch)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refuseIfSwitched(ctx); err != nil {
		return ibc.UpgradeBackup{}, err
	}
	if !s.ring.PendingSwitch() {
		return ibc.UpgradeBackup{}, ErrNotPendingSwitch
	}
	var backup ibc.UpgradeBackup
	if withBackup {
		if s.backup == nil {
			return ibc.UpgradeBackup{}, ErrBackupUnavailable
		}
		b, err := s.backup.BackupBeforeUpgrade(ctx, actorUserID, BackupNote, passphrase)
		if err != nil {
			return ibc.UpgradeBackup{}, fmt.Errorf("pre-key-ring backup: %w", err)
		}
		backup = b
	}
	created, err := s.ring.CreateFirstRing(ctx)
	if err != nil {
		return backup, err
	}
	if !created {
		return backup, ErrAlreadySwitched
	}
	// The ring exists from here on, so its audit row must not be lost to a shutdown cancelling ctx.
	s.audit(context.WithoutCancel(ctx), actorUserID, withBackup, backup)
	s.ring.recheck(ctx)
	afterMasterChange(ctx, s.app, s.ring, s.rekeyer)
	if s.onSwitched != nil {
		s.onSwitched(ctx)
	}
	return backup, nil
}

// copySummary says where the backup went, for the audit row: "copied to A, B; failed for C: reason",
// or that it stays local; failed is true when any location refused it.
func copySummary(b ibc.UpgradeBackup) (summary string, failed bool) {
	if b.KeptLocal || len(b.Copies) == 0 {
		return "kept on this host only: no instance-backup schedule has a storage location", false
	}
	var ok, bad []string
	for _, c := range b.Copies {
		if c.OK {
			ok = append(ok, c.Name)
		} else {
			bad = append(bad, c.Name+": "+c.Error)
		}
	}
	parts := []string{}
	if len(ok) > 0 {
		parts = append(parts, "copied to "+strings.Join(ok, ", "))
	}
	if len(bad) > 0 {
		parts = append(parts, "failed for "+strings.Join(bad, "; "))
	}
	return strings.Join(parts, "; "), len(bad) > 0
}

// StartSwitch refuses at once what it can tell up front (no pending switch, a ring already there, no
// backup provider, a passphrase required or too short), then runs the switch as a job under a context
// detached from the request, so a client timeout after the backup never leaves a backup and no ring.
func (s *Switcher) StartSwitch(ctx context.Context, actorUserID string, in SwitchInput) (*SwitchJob, error) {
	if s == nil || s.ring == nil {
		return nil, fmt.Errorf("%w: no key ring", ErrNotPendingSwitch)
	}
	if err := s.refuseBusy(); err != nil {
		return nil, err
	}
	// The preflight may decrypt a stored backup key, so it runs without jobMu: Job() (the status page)
	// must not wait on it. The busy check is repeated below, under the lock that installs the job.
	if err := s.preflight(ctx, in); err != nil {
		return nil, err
	}
	s.jobMu.Lock()
	defer s.jobMu.Unlock()
	if err := s.refuseBusyLocked(); err != nil {
		return nil, err
	}
	job := &SwitchJob{ID: xid.New().String(), Status: SwitchRunning, WithBackup: in.WithBackup, StartedAt: time.Now().UTC()}
	s.job = job
	jobCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), switchTimeout)
	s.cancelJob = cancel
	s.wg.Add(1)
	// goroutine lifecycle: ends when the switch returns; Stop cancels jobCtx through cancelJob and waits on wg.
	go func() {
		defer s.wg.Done()
		defer cancel()
		s.persist(jobCtx)
		stopBeat := s.beat(jobCtx, job.ID)
		backup, err := s.SwitchToKeyRing(jobCtx, actorUserID, in.WithBackup, in.Passphrase)
		if err != nil && !errors.Is(err, ErrAlreadySwitched) {
			// Audited before the job reads as finished, so the status page never shows a failure
			// the trail does not have yet.
			s.auditFailure(context.WithoutCancel(jobCtx), actorUserID, in.WithBackup, string(switchFailureCode(err)))
		} else if backup.ExportID != "" {
			// The ring exists (here or on the node that won); Switcher.mu is released, so a slow upload
			// holds up neither the ring nor another caller.
			s.markCopying(job.ID, backup.ExportID)
			s.persist(jobCtx)
			backup = s.CopyBackupOffsite(jobCtx, actorUserID, backup)
		}
		stopBeat()
		s.finish(job.ID, backup, err)
		s.persist(jobCtx)
	}()
	snapshot := *job
	return &snapshot, nil
}

// CopyBackupOffsite copies the pre-switch backup to its schedule's storage locations and audits the
// outcome as ActionSwitchBackupCopy; a failed copy is reported in the result, never returned.
func (s *Switcher) CopyBackupOffsite(ctx context.Context, actorUserID string, backup ibc.UpgradeBackup) ibc.UpgradeBackup {
	if s.backup == nil || backup.ExportID == "" {
		return backup
	}
	backup = s.backup.CopyUpgradeBackup(ctx, backup)
	// The provider redacts already; redacting again here keeps the job, the status API and the audit
	// safe whatever a provider returns.
	for i := range backup.Copies {
		backup.Copies[i].Error = redactCopyError(backup.Copies[i].Error)
	}
	s.auditCopy(context.WithoutCancel(ctx), actorUserID, backup)
	return backup
}

// urlQueryRegex matches a URL's query string. A presigned storage URL signs in parameters whose names
// carry no credential word (X-Amz-Signature, sig), which core/redact cannot recognise, so it is cut whole.
var urlQueryRegex = regexp.MustCompile(`(https?://[^\s"'?]+)\?[^\s"']*`)

// redactCopyError cuts every URL query string, then applies core/redact; host, path and status stay.
func redactCopyError(s string) string {
	return redact.ErrorDetail(urlQueryRegex.ReplaceAllString(s, "$1?[REDACTED]"))
}

// markCopying shows the job as copying: the ring exists and the backup is on its way off the host.
func (s *Switcher) markCopying(id, exportID string) {
	s.jobMu.Lock()
	defer s.jobMu.Unlock()
	if s.job == nil || s.job.ID != id {
		return
	}
	s.job.Status, s.job.BackupID = SwitchCopying, exportID
}

// auditCopy records where the pre-switch backup went, at warning severity when a location refused it.
// The per-location reasons were redacted where the instance-backup module stored them.
func (s *Switcher) auditCopy(ctx context.Context, actorUserID string, backup ibc.UpgradeBackup) {
	if s.app == nil || s.app.AuditLog == nil {
		return
	}
	summary, failed := copySummary(backup)
	entry := audit.Entry{Action: ActionSwitchBackupCopy, Severity: "info", EntityType: "instance_backup", EntityID: backup.ExportID,
		Details: "pre-key-ring backup " + summary}
	if failed {
		entry.Severity = "warning"
	}
	if err := s.app.AuditLog.RecordContext(ctx, actorUserID, "", entry); err != nil {
		s.logger().Warn("auditing the pre-switch backup copy failed", "error", err)
	}
}

// refuseBusy is refuseBusyLocked under jobMu.
func (s *Switcher) refuseBusy() error {
	s.jobMu.Lock()
	defer s.jobMu.Unlock()
	return s.refuseBusyLocked()
}

// refuseBusyLocked refuses while a switch job runs or the switcher is stopping; the caller holds jobMu.
func (s *Switcher) refuseBusyLocked() error {
	if s.job != nil && (s.job.Status == SwitchRunning || s.job.Status == SwitchCopying) {
		return ErrSwitchRunning
	}
	if s.stopped {
		return fmt.Errorf("%w: shutting down", ErrNotPendingSwitch)
	}
	return nil
}

// preflight checks a switch request without changing anything.
func (s *Switcher) preflight(ctx context.Context, in SwitchInput) error {
	if err := s.refuseIfSwitched(ctx); err != nil {
		return err
	}
	if !s.ring.PendingSwitch() {
		return ErrNotPendingSwitch
	}
	if !in.WithBackup {
		return nil
	}
	if s.backup == nil {
		return ErrBackupUnavailable
	}
	return s.backup.CheckUpgradeKey(ctx, in.Passphrase)
}

// finish records a job's outcome; a lost race after a backup is a finished switch whose backup is
// not a guaranteed pre-switch copy.
func (s *Switcher) finish(id string, backup ibc.UpgradeBackup, err error) {
	s.jobMu.Lock()
	defer s.jobMu.Unlock()
	if s.job == nil || s.job.ID != id {
		return
	}
	now := time.Now().UTC()
	s.job.FinishedAt = &now
	s.job.BackupID = backup.ExportID
	if backup.ExportID != "" {
		s.job.Copies, s.job.KeptLocal = backup.Copies, backup.KeptLocal
	}
	switch {
	case err == nil:
		s.job.Status = SwitchDone
	case errors.Is(err, ErrAlreadySwitched):
		s.job.Status = SwitchDone
		s.job.AlreadySwitched = true
		s.job.BackupNotPreSwitch = backup.ExportID != ""
	default:
		s.job.Status = SwitchFailed
		s.job.Code = string(switchFailureCode(err))
		s.logger().Error("switching to the encryption key ring failed", "job", id, "error", err)
	}
}

// auditFailure records a failed switch at warning severity with its failure code only; the cause
// (which may name a path) stays in the log, and the passphrase is never in either.
func (s *Switcher) auditFailure(ctx context.Context, actorUserID string, withBackup bool, code string) {
	if s.app == nil || s.app.AuditLog == nil {
		return
	}
	entry := audit.Entry{Action: ActionSwitch, Severity: "warning", EntityType: "encryption_key",
		Details: fmt.Sprintf("switch to the encryption key ring failed (with_backup=%t, code=%s); nothing was changed", withBackup, code)}
	if err := s.app.AuditLog.RecordContext(ctx, actorUserID, "", entry); err != nil {
		s.logger().Warn("auditing the failed switch to the key ring failed", "error", err)
	}
}

// Job returns a copy of this node's latest switch job, or nil when none ran since start.
func (s *Switcher) Job() *SwitchJob {
	if s == nil {
		return nil
	}
	s.jobMu.Lock()
	defer s.jobMu.Unlock()
	if s.job == nil {
		return nil
	}
	snapshot := *s.job
	return &snapshot
}

// Stop cancels a running switch job and waits for it, or for ctx; a backup cut short leaves no ring.
func (s *Switcher) Stop(ctx context.Context) error {
	if s == nil {
		return nil
	}
	s.jobMu.Lock()
	s.stopped = true
	if s.cancelJob != nil {
		s.cancelJob()
	}
	s.jobMu.Unlock()
	done := make(chan struct{})
	// goroutine lifecycle: ends when every switch job has returned.
	go func() {
		s.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *Switcher) logger() *slog.Logger {
	if s.app != nil && s.app.Logger != nil {
		return s.app.Logger
	}
	return slog.Default()
}

// refuseIfSwitched returns ErrAlreadySwitched, after loading the stored ring, when one exists; another
// node's switch may not have reached this node's 30 s reload yet.
func (s *Switcher) refuseIfSwitched(ctx context.Context) error {
	keys, err := s.ring.store.Keys(ctx)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrKeyRing, err)
	}
	if len(keys) == 0 {
		return nil
	}
	if err := s.ring.Reload(ctx); err != nil {
		return fmt.Errorf("%w: %w", ErrKeyRing, err)
	}
	return ErrAlreadySwitched
}

// audit records the switch; a failure to audit is logged, since the ring exists either way.
func (s *Switcher) audit(ctx context.Context, actorUserID string, withBackup bool, backup ibc.UpgradeBackup) {
	if s.app == nil || s.app.AuditLog == nil {
		return
	}
	entry := audit.Entry{Action: ActionSwitch, Severity: "info", EntityType: "encryption_key",
		Details: fmt.Sprintf("switched to the encryption key ring (with_backup=true, backup_id=%s); the off-site copy follows as %s", backup.ExportID, ActionSwitchBackupCopy)}
	if !withBackup {
		entry.Severity = "warning"
		entry.Details = "switched to the encryption key ring (with_backup=false); a downgrade has no backup to return to"
	}
	if err := s.app.AuditLog.RecordContext(ctx, actorUserID, "", entry); err != nil {
		s.logger().Warn("auditing the switch to the key ring failed", "error", err)
	}
}
