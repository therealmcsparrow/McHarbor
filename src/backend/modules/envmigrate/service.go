// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package envmigrate

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/rs/xid"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	containersc "github.com/therealmcsparrow/mcharbor/core/contracts/containers"
	dr "github.com/therealmcsparrow/mcharbor/core/contracts/dataroot"
	ibc "github.com/therealmcsparrow/mcharbor/core/contracts/instancebackup"
	maintc "github.com/therealmcsparrow/mcharbor/core/contracts/maintenance"
	stacksc "github.com/therealmcsparrow/mcharbor/core/contracts/stacks"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

// The service's refusals; the handler maps each to its code.
var (
	ErrInvalid           = errors.New("envmigrate: the request is not valid")
	ErrSameEnvironment   = errors.New("envmigrate: source and target are the same environment")
	ErrForbidden         = errors.New("envmigrate: permission denied at the source or the target")
	ErrSourceUnreachable = errors.New("envmigrate: the source environment cannot be reached")
	ErrTargetUnreachable = errors.New("envmigrate: the target environment cannot be reached")
	ErrBlocked           = errors.New("envmigrate: the plan has blocking findings")
	ErrWrongState        = errors.New("envmigrate: the migration is not in a state that allows this")
	ErrBusy              = errors.New("envmigrate: another migration is running on one of these environments")
	ErrConfirm           = errors.New("envmigrate: the step was not confirmed")
	ErrConfirmName       = errors.New("envmigrate: the typed name does not match the source environment")
	ErrBackupUnavailable = errors.New("envmigrate: instance backups are not available")
	ErrEnvNotFound       = errors.New("envmigrate: environment not found")
	ErrCopyUnavailable   = errors.New("envmigrate: data copying is not available (the containers module is not linked)")
	ErrSourceRunning     = errors.New("envmigrate: a container of a moved workload is running on the old host")
	ErrCommitIncomplete  = errors.New("envmigrate: some old containers or volumes are still present")
	ErrRetireBlocked     = errors.New("envmigrate: the old environment cannot be retired yet")
	ErrBothHostsAtRisk   = errors.New("envmigrate: the stack could not be stopped on the new host, so it was not started on the old one")
	ErrSourceRemoved     = errors.New("envmigrate: a commit step already removed part of the old copy")
	ErrSourceGone        = errors.New("envmigrate: the old copy is not complete on the old host, so the new copy was left in place")
	ErrOpBusy            = errors.New("envmigrate: a commit step or a rollback of this migration is in progress")
	ErrLockLost          = errors.New("envmigrate: the step lost its operation lock to another node and stopped")
	ErrDataRootMove      = errors.New("envmigrate: a data-root move is running for a workload this migration covers")
)

// stringPerm is a permission key; plan helpers take several of them.
type stringPerm = rbac.Permission

// Actor is the user a request or a run acts as.
type Actor struct {
	ID       string
	Username string
}

// Authorizer answers one permission at one environment.
type Authorizer interface {
	HasPermission(ctx context.Context, userID, envID string, perm rbac.Permission) (bool, error)
}

// Vault is the slice of core/secrets a migration uses: names and server-side copies, never values.
type Vault interface {
	ReferencedByStacks(ctx context.Context, stackIDs []string) ([]secrets.StackSecretUse, error)
	EnvironmentSecretExists(ctx context.Context, name, envID string) (bool, error)
	CopyToEnvironment(ctx context.Context, userID, secretID, targetEnv string) (*secrets.Secret, error)
}

// Auditor writes an audit row for work no request carries (the background run).
type Auditor interface {
	RecordContext(ctx context.Context, userID, username string, e audit.Entry) error
}

// Deps is what the service runs on. Copier, Mover, DataRoot, Maint and Backup may be nil: a plan then
// says copying is unavailable, containers cannot move, or the step is skipped.
type Deps struct {
	DB       *sql.DB
	Stacks   stacksc.Rehomer
	Copier   containersc.DataCopier
	Mover    containersc.ContainerMover
	Hosts    Hosts
	Vault    Vault
	DataRoot dr.Resolver
	// Moves reports running data-root moves; a migration never plans or starts over one.
	Moves  dr.MoveActivity
	Maint  maintc.Switch
	Backup ibc.PreUpgrade
	Authz  Authorizer
	Audit  Auditor
	Log    *slog.Logger
	// Holds reports whether this node still leads the run; nil means always (single node).
	Holds func() bool
	// VerifyTimeout bounds the wait for healthy services after up; zero means five minutes.
	VerifyTimeout time.Duration
	// PollInterval is the health poll interval; zero means five seconds.
	PollInterval time.Duration
	// MinStepTimeout and MaxStepTimeout bound one copy with its checks (30 minutes and 24 hours when
	// zero); between them the deadline scales with the data. A plan warns when a copy would need more.
	MinStepTimeout time.Duration
	MaxStepTimeout time.Duration
	// NodeID names this cluster node in an operation lock's owner; OpLockStale is how long a lock may
	// go without a heartbeat before another node takes it over (two minutes when zero), OpHeartbeat
	// how often the holder refreshes it (thirty seconds when zero).
	NodeID      string
	OpLockStale time.Duration
	OpHeartbeat time.Duration
	Now         func() time.Time
	// Store is filled by NewService.
	Store *store
}

// Service plans, runs, rolls back and commits environment migrations.
type Service struct {
	d      Deps
	events *hub
	mu     sync.Mutex
	// running holds the ids of migrations a worker on this node is driving.
	running map[string]bool
	// wg tracks the workers so Stop can wait for them.
	wg sync.WaitGroup
	// bootID tells this process apart from an earlier run of the same node, so a lock the earlier run
	// held when it died is recognised as orphaned at start-up.
	bootID string
}

// NewService builds the service around d.
func NewService(d Deps) *Service {
	if d.Log == nil {
		d.Log = slog.Default()
	}
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.VerifyTimeout == 0 {
		d.VerifyTimeout = 5 * time.Minute
	}
	if d.PollInterval == 0 {
		d.PollInterval = 5 * time.Second
	}
	if d.MinStepTimeout == 0 {
		d.MinStepTimeout = 30 * time.Minute
	}
	if d.MaxStepTimeout == 0 {
		d.MaxStepTimeout = 24 * time.Hour
	}
	if d.OpLockStale == 0 {
		d.OpLockStale = 2 * time.Minute
	}
	if d.OpHeartbeat == 0 {
		d.OpHeartbeat = 30 * time.Second
	}
	d.Store = &store{db: d.DB}
	return &Service{d: d, events: newHub(), running: map[string]bool{}, bootID: xid.New().String()}
}

func (s *Service) now() time.Time { return s.d.Now() }

func (s *Service) stamp() string { return s.now().UTC().Format(time.RFC3339) }

// require answers one permission at one environment; an unknown answer is a refusal.
func (s *Service) require(ctx context.Context, userID, envID string, perm rbac.Permission) error {
	if userID == "system" {
		return nil
	}
	if s.d.Authz == nil {
		return ErrForbidden
	}
	ok, err := s.d.Authz.HasPermission(ctx, userID, envID, perm)
	if err != nil {
		return fmt.Errorf("checking %s: %w", perm, err)
	}
	if !ok {
		return ErrForbidden
	}
	return nil
}

// requireBoth checks perm at the source and at the target: a migration acts on both.
func (s *Service) requireBoth(ctx context.Context, userID, source, target string, perm rbac.Permission) error {
	if err := s.require(ctx, userID, source, perm); err != nil {
		return err
	}
	return s.require(ctx, userID, target, perm)
}

// Get returns a migration after checking environments.migrate at both of its environments.
func (s *Service) Get(ctx context.Context, user Actor, id string) (*Migration, error) {
	m, err := s.d.Store.get(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := s.requireBoth(ctx, user.ID, m.SourceEnv, m.TargetEnv, PermEnvironmentsMigrate); err != nil {
		return nil, err
	}
	return m, nil
}

// List returns the migrations touching envID that the user may see.
func (s *Service) List(ctx context.Context, user Actor, envID string) ([]Migration, error) {
	all, err := s.d.Store.list(ctx, envID)
	if err != nil {
		return nil, err
	}
	out := []Migration{}
	for _, m := range all {
		if s.requireBoth(ctx, user.ID, m.SourceEnv, m.TargetEnv, PermEnvironmentsMigrate) == nil {
			out = append(out, m)
		}
	}
	return out, nil
}

// Start moves a planned migration to running after re-checking every key and the plan's findings;
// the leader's worker picks it up.
func (s *Service) Start(ctx context.Context, user Actor, id string) (*Migration, error) {
	m, err := s.Get(ctx, user, id)
	if err != nil {
		return nil, err
	}
	if m.Status != StatusPlanned {
		return nil, ErrWrongState
	}
	if m.Plan.Blocking() {
		return nil, ErrBlocked
	}
	if err := s.requireItems(ctx, user.ID, m); err != nil {
		return nil, err
	}
	moving, err := s.dataRootMoving(ctx, m.Plan)
	if err != nil {
		return nil, err
	}
	if len(moving) > 0 {
		return nil, fmt.Errorf("%w: %s", ErrDataRootMove, strings.Join(moving, ", "))
	}
	for _, env := range []string{m.SourceEnv, m.TargetEnv} {
		busy, err := s.d.Store.activeFor(ctx, env, m.ID)
		if err != nil {
			return nil, err
		}
		if busy {
			return nil, ErrBusy
		}
	}
	ok, err := s.d.Store.setStatus(ctx, id, StatusRunning, StatusPlanned)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrWrongState
	}
	if err := s.d.Store.markStarted(ctx, id, s.stamp(), user); err != nil {
		return nil, err
	}
	s.publish(Event{MigrationID: id, Phase: "run", Status: StatusRunning})
	return s.d.Store.get(ctx, id)
}

// dataRootMoving names the stacks and containers of p that a running data-root move on the source holds.
// Both would stop, copy and repoint the same workload, so either one waits for the other to end.
func (s *Service) dataRootMoving(ctx context.Context, p Plan) ([]string, error) {
	if s.d.Moves == nil {
		return nil, nil
	}
	held, err := s.d.Moves.MovingWorkloads(ctx, p.SourceEnv)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrDataRootMove, err)
	}
	stacks, containers := map[string]bool{}, map[string]bool{}
	for _, w := range held {
		switch w.Kind {
		case KindStack:
			stacks[w.Ref], stacks[w.Name] = true, true
		case KindContainer:
			containers[w.Ref], containers[w.Name] = true, true
		}
	}
	var out []string
	for _, st := range p.Stacks {
		if stacks[st.ID] || stacks[st.Name] {
			out = append(out, st.Name)
		}
	}
	for _, c := range p.Containers {
		if containers[c.ID] || containers[c.Name] {
			out = append(out, c.Name)
		}
	}
	return out, nil
}

// requireItems re-checks each item's own keys: stacks.manage or containers.manage at both, and the
// secrets keys at the target for a copy.
func (s *Service) requireItems(ctx context.Context, userID string, m *Migration) error {
	need := map[rbac.Permission]bool{}
	for _, it := range m.Items {
		switch it.Kind {
		case KindStack:
			need[permStacksManage] = true
		case KindContainer:
			need[permContainersManage] = true
		case KindSecret:
			if err := s.require(ctx, userID, m.TargetEnv, permSecretsManage); err != nil {
				return err
			}
			if err := s.require(ctx, userID, m.TargetEnv, permSecretsUse); err != nil {
				return err
			}
		}
	}
	for perm := range need {
		if err := s.requireBoth(ctx, userID, m.SourceEnv, m.TargetEnv, perm); err != nil {
			return err
		}
	}
	return nil
}

// Pause stops a running migration after the group in flight; Resume carries on from there.
func (s *Service) Pause(ctx context.Context, user Actor, id string) (*Migration, error) {
	return s.transition(ctx, user, id, StatusPaused, StatusRunning)
}

// Resume restarts a paused migration from the next unfinished item.
func (s *Service) Resume(ctx context.Context, user Actor, id string) (*Migration, error) {
	m, err := s.Get(ctx, user, id)
	if err != nil {
		return nil, err
	}
	if err := s.requireItems(ctx, user.ID, m); err != nil {
		return nil, err
	}
	return s.transition(ctx, user, id, StatusRunning, StatusPaused)
}

// Cancel stops a migration and rolls back every stack and container it moved; a planned one is just
// closed. Nothing is cancelled once the source containers were removed.
func (s *Service) Cancel(ctx context.Context, user Actor, id string, confirm bool) (*Migration, error) {
	if !confirm {
		return nil, ErrConfirm
	}
	m, err := s.Get(ctx, user, id)
	if err != nil {
		return nil, err
	}
	if m.CommittedContainers != "" {
		return nil, ErrWrongState
	}
	if err := s.requireItems(ctx, user.ID, m); err != nil {
		return nil, err
	}
	if touched := sourceRemovedRefs(m); len(touched) > 0 {
		return nil, fmt.Errorf("%w: %s", ErrSourceRemoved, strings.Join(touched, ", "))
	}
	// finished_at is cleared so the leader's worker picks the migration up and rolls back what moved,
	// for a run that already ended (done or failed) as much as for one in flight. The statement itself
	// refuses while a commit holds the operation lock or after one removed anything.
	ok, err := s.d.Store.cancel(ctx, id, s.d.OpLockStale)
	if err != nil {
		return nil, err
	}
	if !ok {
		current, getErr := s.d.Store.get(ctx, id)
		if getErr == nil {
			if touched := sourceRemovedRefs(current); len(touched) > 0 {
				return nil, fmt.Errorf("%w: %s", ErrSourceRemoved, strings.Join(touched, ", "))
			}
		}
		return nil, ErrOpBusy
	}
	s.publish(Event{MigrationID: id, Phase: "run", Status: StatusCancelled})
	return s.d.Store.get(ctx, id)
}

func (s *Service) transition(ctx context.Context, user Actor, id, to string, from ...string) (*Migration, error) {
	if _, err := s.Get(ctx, user, id); err != nil {
		return nil, err
	}
	ok, err := s.d.Store.setStatus(ctx, id, to, from...)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrWrongState
	}
	s.publish(Event{MigrationID: id, Phase: "run", Status: to})
	return s.d.Store.get(ctx, id)
}

// RollbackItem rolls one moved stack or container back to the source: stop on the target, rehome back,
// up on the source. It is refused once the source containers were removed.
func (s *Service) RollbackItem(ctx context.Context, user Actor, id, itemID string, confirm bool) (*Item, error) {
	if !confirm {
		return nil, ErrConfirm
	}
	if _, err := s.Get(ctx, user, id); err != nil {
		return nil, err
	}
	// The operation lock keeps a commit step from removing the old copy while this rolls back to it.
	ctx, release, err := s.acquireOp(ctx, id, nil)
	if err != nil {
		return nil, err
	}
	defer release()
	m, err := s.d.Store.get(ctx, id)
	if err != nil {
		return nil, err
	}
	if m.CommittedContainers != "" || m.Status == StatusRunning {
		return nil, ErrWrongState
	}
	if err := s.requireItems(ctx, user.ID, m); err != nil {
		return nil, err
	}
	for i := range m.Items {
		it := &m.Items[i]
		if it.ID != itemID {
			continue
		}
		if it.Kind == KindSecret || it.Status == ItemRolledBack || it.Status == ItemPending || it.Status == ItemSkipped {
			return nil, ErrWrongState
		}
		if it.Verify.SourceRemoved {
			return nil, fmt.Errorf("%w: %s", ErrSourceRemoved, it.Ref)
		}
		if err := s.rollbackHeld(ctx, m, it, "rolled back by "+user.Username); err != nil {
			if errors.Is(err, ErrLockLost) {
				s.auditRun(ctx, user, m, "envmigrate.stack_rolled_back", it.Ref, "stopped: operation lock lost")
			}
			return it, err
		}
		if err := s.stillHeld(ctx); err != nil {
			s.auditRun(ctx, user, m, "envmigrate.stack_rolled_back", it.Ref, "done, but the operation lock was lost before it was recorded")
			return it, err
		}
		s.auditRun(ctx, user, m, "envmigrate.stack_rolled_back", it.Ref, "manual rollback")
		return it, nil
	}
	return nil, ErrNotFound
}

// lockOwner names this process in an operation lock: the node and this run's boot id.
func (s *Service) lockOwner() string { return s.d.NodeID + ":" + s.bootID }

// lockToken is one acquisition's stored lock value: the owner, then a nonce, so two steps of the same
// process never share a token and one's release cannot clear the other's lock.
func (s *Service) lockToken() string { return s.lockOwner() + "|" + xid.New().String() }

// lease is one holder's claim on a migration's operation lock. lost turns true when a heartbeat fails
// to renew it; from then on the holder stops before its next removal or start.
type lease struct {
	id    string
	token string
	lost  atomic.Bool
}

type leaseCtxKey struct{}

// withLease carries the lease down to the item saves and safe-point checks of a lock-guarded step.
func withLease(ctx context.Context, l *lease) context.Context {
	return context.WithValue(ctx, leaseCtxKey{}, l)
}

func leaseFrom(ctx context.Context) *lease {
	l, _ := ctx.Value(leaseCtxKey{}).(*lease)
	return l
}

// stillHeld is the safe point a lock-guarded step passes before each removal or start: it fails with
// ErrLockLost once a heartbeat failed or the database shows another token, and passes without a lease.
func (s *Service) stillHeld(ctx context.Context) error {
	l := leaseFrom(ctx)
	if l == nil {
		return nil
	}
	if l.lost.Load() {
		return ErrLockLost
	}
	owns, err := s.d.Store.ownsOp(ctx, l.id, l.token)
	if err != nil {
		l.lost.Store(true)
		return fmt.Errorf("%w: %w", ErrLockLost, err)
	}
	if !owns {
		l.lost.Store(true)
		return ErrLockLost
	}
	return nil
}

// acquireOp takes the migration's operation lock and keeps it alive with a heartbeat until the returned
// func runs; that func releases it, recording source_touched when *touched says the step removed
// anything. The returned context carries the lease. A heartbeat that does not land marks the lease lost.
func (s *Service) acquireOp(ctx context.Context, id string, touched *bool) (context.Context, func(), error) {
	l := &lease{id: id, token: s.lockToken()}
	locked, err := s.d.Store.lockOp(ctx, id, l.token, s.d.OpLockStale)
	if err != nil {
		return ctx, nil, err
	}
	if !locked {
		return ctx, nil, ErrOpBusy
	}
	stop := make(chan struct{})
	beaten := make(chan struct{})
	// goroutine lifecycle: the heartbeat ends when the returned release func closes stop, or at the
	// first beat that does not land, since a lease once lost is never trusted again.
	go func() {
		defer close(beaten)
		t := time.NewTicker(s.d.OpHeartbeat)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				ok, err := s.d.Store.beatOp(context.WithoutCancel(ctx), id, l.token)
				if err != nil || !ok {
					l.lost.Store(true)
					s.d.Log.Error("envmigrate: the operation lock could not be renewed; the step stops at its next safe point",
						"migration", id, "error", err)
					return
				}
			}
		}
	}()
	return withLease(ctx, l), func() {
		close(stop)
		<-beaten
		flag := false
		if touched != nil {
			flag = *touched
		}
		if err := s.d.Store.unlockOp(context.WithoutCancel(ctx), id, l.token, flag); err != nil {
			s.d.Log.Error("envmigrate: releasing the operation lock failed", "migration", id, "error", err)
		}
	}, nil
}

// ReleaseOrphanLocks runs at start-up: a lock this node took in an earlier run (another boot id) has no
// living owner, so it is released. Item marks and source_touched stay, so what a crashed commit step
// already removed still refuses a cancel or rollback. Another node's lock is left to its heartbeat.
func (s *Service) ReleaseOrphanLocks(ctx context.Context) {
	held, err := s.d.Store.locks(ctx)
	if err != nil {
		s.d.Log.Error("envmigrate: reading operation locks failed", "error", err)
		return
	}
	for id, value := range held {
		owner, _, ok := strings.Cut(value, "|")
		sep := strings.LastIndex(owner, ":")
		if !ok || sep < 0 || owner[:sep] != s.d.NodeID || owner[sep+1:] == s.bootID {
			continue
		}
		if err := s.d.Store.dropLock(ctx, id, value); err != nil {
			s.d.Log.Error("envmigrate: releasing an orphaned lock failed", "migration", id, "error", err)
			continue
		}
		s.d.Log.Warn("envmigrate: released the operation lock of a step this node did not finish", "migration", id)
	}
}

// sourceRemovedRefs names the items a commit step already removed part of the old copy of.
func sourceRemovedRefs(m *Migration) []string {
	var out []string
	for _, it := range m.Items {
		if it.Verify.SourceRemoved {
			out = append(out, it.Ref)
		}
	}
	return out
}

func (s *Service) auditRun(ctx context.Context, user Actor, m *Migration, action, name, details string) {
	if s.d.Audit == nil {
		return
	}
	if err := s.d.Audit.RecordContext(ctx, user.ID, user.Username, audit.Entry{
		Action: action, Severity: "warning", EntityType: "env_migration", EntityID: m.ID, EntityName: name,
		EnvironmentID: m.SourceEnv, Details: details,
	}); err != nil {
		s.d.Log.Error("envmigrate: writing the audit row failed", "action", action, "error", err)
	}
}

// publish sends one progress event to every subscriber of the migration.
func (s *Service) publish(e Event) { s.events.publish(e) }

// Subscribe returns a channel of the migration's progress events and the function that ends it.
func (s *Service) Subscribe(id string) (<-chan Event, func()) { return s.events.subscribe(id) }
