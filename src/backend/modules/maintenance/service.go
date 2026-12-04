// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package maintenance

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/rs/xid"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/cronspec"
	"github.com/therealmcsparrow/mcharbor/core/db"
)

// Errors the handler maps to i18n codes.
var (
	ErrEnvNotFound    = errors.New("environment not found")
	ErrInvalidUntil   = errors.New("the end time must be a future RFC 3339 time")
	ErrInvalidCron    = errors.New("the schedule is not a valid five-field cron expression")
	ErrInvalidLength  = errors.New("the window length must be between 1 and 10080 minutes")
	ErrNotActive      = errors.New("the environment is not in maintenance")
	ErrWindowNotFound = errors.New("maintenance window not found")
	ErrReasonTooLong  = errors.New("the reason is too long")
)

// maxWindowMinutes caps one window at a week.
const maxWindowMinutes = 10080

// cacheTTL is how long the gate answers from memory; transitions on this node refresh it at once,
// and a transition on another cluster node is seen within this time.
const cacheTTL = 5 * time.Second

// Ticket is the change record opened when maintenance starts and closed when it ends.
type Ticket struct {
	Key             string
	EnvironmentID   string
	EnvironmentName string
	Reason          string
	Actor           string
}

// ChangeTickets opens and closes a change ticket on the configured ITSM channel. The module
// declares it so it never imports the itsm module; an implementation with no channel does nothing.
type ChangeTickets interface {
	Open(ctx context.Context, t Ticket) error
	Close(ctx context.Context, t Ticket) error
}

// Service owns the maintenance flag, its windows and the gate the alerts, auto-heal and update
// modules consult.
type Service struct {
	db      *sql.DB
	logger  *slog.Logger
	audit   *audit.Logger
	tickets ChangeTickets
	drainer *Drainer
	authz   DrainAuthorizer
	now     func() time.Time

	mu      sync.Mutex
	cache   map[string]State
	cacheAt time.Time
}

// NewService builds a Service; audit may be nil.
func NewService(database *sql.DB, logger *slog.Logger, auditLog *audit.Logger) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{db: database, logger: logger, audit: auditLog, now: func() time.Time { return time.Now().UTC() }}
}

// SetTickets installs the ITSM change-ticket sink; nil removes it.
func (s *Service) SetTickets(t ChangeTickets) { s.tickets = t }

// SetDrainer installs the plugin drainer.
func (s *Service) SetDrainer(d *Drainer) { s.drainer = d }

// SetDrainAuthorizer installs the check a scheduled drain makes against its window's creator; with
// none installed a scheduled window never drains.
func (s *Service) SetDrainAuthorizer(a DrainAuthorizer) { s.authz = a }

// Drainer returns the plugin drainer, which may be nil.
func (s *Service) Drainer() *Drainer { return s.drainer }

func (s *Service) invalidate() {
	s.mu.Lock()
	s.cacheAt = time.Time{}
	s.mu.Unlock()
}

// InMaintenance reports whether envID is in maintenance. It fails open: a read error means the
// environment is treated as not in maintenance, so a broken table never silences real alerts.
func (s *Service) InMaintenance(ctx context.Context, envID string) bool {
	if s == nil || envID == "" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cache == nil || s.now().Sub(s.cacheAt) > cacheTTL {
		states, err := s.listLocked(ctx)
		if err != nil {
			s.logger.Warn("maintenance: reading the flag failed", "error", err)
			return false
		}
		s.cache = make(map[string]State, len(states))
		for _, st := range states {
			s.cache[st.EnvironmentID] = st
		}
		s.cacheAt = s.now()
	}
	_, ok := s.cache[envID]
	return ok
}

const stateColumns = `m.environment_id, COALESCE(e.name, ''), m.reason, m.ends_at, m.drain, m.drain_report, m.source, m.window_id, m.ticket_ref, m.started_by, m.started_at, m.drained_by_id, m.drained_by_name`

func scanState(row interface{ Scan(...any) error }) (State, error) {
	var st State
	var drain int
	var report string
	if err := row.Scan(&st.EnvironmentID, &st.EnvironmentName, &st.Reason, &st.Until, &drain, &report, &st.Source, &st.WindowID, &st.TicketKey, &st.StartedBy, &st.StartedAt, &st.DrainedByID, &st.DrainedByName); err != nil {
		return State{}, err
	}
	st.Drain = drain != 0
	if report != "" {
		var rep DrainReport
		if err := json.Unmarshal([]byte(report), &rep); err == nil {
			st.DrainReport = &rep
		}
	}
	return st, nil
}

func (s *Service) listLocked(ctx context.Context) ([]State, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+stateColumns+` FROM maintenance_state m
		LEFT JOIN environments e ON e.id = m.environment_id ORDER BY m.started_at DESC LIMIT 1000`)
	if err != nil {
		return nil, fmt.Errorf("listing maintenance: %w", err)
	}
	defer rows.Close() //nolint:errcheck // a close failure after a full read changes nothing
	out := []State{}
	for rows.Next() {
		st, err := scanState(rows)
		if err != nil {
			return nil, fmt.Errorf("scanning maintenance: %w", err)
		}
		out = append(out, st)
	}
	return out, rows.Err()
}

// List returns every environment currently in maintenance.
func (s *Service) List(ctx context.Context) ([]State, error) { return s.listLocked(ctx) }

// Get returns envID's maintenance state, or nil when it is not in maintenance.
func (s *Service) Get(ctx context.Context, envID string) (*State, error) {
	st, err := scanState(s.db.QueryRowContext(ctx, `SELECT `+stateColumns+` FROM maintenance_state m
		LEFT JOIN environments e ON e.id = m.environment_id WHERE m.environment_id = ?`, envID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading maintenance: %w", err)
	}
	return &st, nil
}

func (s *Service) envName(ctx context.Context, envID string) (string, error) {
	var name string
	err := s.db.QueryRowContext(ctx, `SELECT name FROM environments WHERE id = ?`, envID).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrEnvNotFound
	}
	if err != nil {
		return "", fmt.Errorf("reading environment: %w", err)
	}
	return name, nil
}

// parseUntil validates an optional end time against now and returns it in UTC.
func parseUntil(raw string, now time.Time) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil || !t.After(now) {
		return "", ErrInvalidUntil
	}
	return t.UTC().Format(time.RFC3339), nil
}

// Enter puts envID into maintenance on an operator's request, running the drain first when asked.
// user is the operator the drain runs as; a nil user never drains.
func (s *Service) Enter(ctx context.Context, actor Actor, user *auth.User, envID string, req EnterRequest) (*State, error) {
	return s.enter(ctx, actor, user, envID, req, SourceManual, "")
}

func (s *Service) enter(ctx context.Context, actor Actor, user *auth.User, envID string, req EnterRequest, source, windowID string) (*State, error) {
	if len([]rune(req.Reason)) > MaxReasonLength {
		return nil, ErrReasonTooLong
	}
	until, err := parseUntil(req.Until, s.now())
	if err != nil {
		return nil, err
	}
	name, err := s.envName(ctx, envID)
	if err != nil {
		return nil, err
	}
	prior, err := s.Get(ctx, envID)
	if err != nil {
		return nil, err
	}
	stamp := s.now().Format(time.RFC3339)
	drain := 0
	if req.Drain {
		drain = 1
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO maintenance_state
		(environment_id, reason, ends_at, drain, drain_report, source, window_id, ticket_ref, started_by, started_at, updated_at)
		VALUES (?, ?, ?, ?, '', ?, ?, '', ?, ?, ?)
		ON CONFLICT(environment_id) DO UPDATE SET reason = excluded.reason, ends_at = excluded.ends_at,
		drain = excluded.drain, updated_at = excluded.updated_at`,
		envID, strings.TrimSpace(req.Reason), until, drain, source, windowID, actor.Username, stamp, stamp); err != nil {
		return nil, fmt.Errorf("saving maintenance: %w", err)
	}
	s.invalidate()
	if prior == nil {
		s.openTicket(ctx, envID, name, req.Reason, actor)
		s.openHistory(ctx, envID, name, strings.TrimSpace(req.Reason), actor, historySource(source, until))
	} else {
		s.updateHistory(ctx, envID, strings.TrimSpace(req.Reason), until)
	}
	if req.Drain && user != nil {
		if _, err := s.drain(ctx, envID, user); err != nil {
			return nil, err
		}
	}
	return s.Get(ctx, envID)
}

func ticketKey(envID, startedAt string) string { return "maintenance:" + envID + ":" + startedAt }

func (s *Service) openTicket(ctx context.Context, envID, name, reason string, actor Actor) {
	if s.tickets == nil {
		return
	}
	st, err := s.Get(ctx, envID)
	if err != nil || st == nil {
		return
	}
	key := ticketKey(envID, st.StartedAt)
	if err := s.tickets.Open(ctx, Ticket{Key: key, EnvironmentID: envID, EnvironmentName: name, Reason: reason, Actor: actor.Username}); err != nil {
		s.logger.Warn("maintenance: opening the change ticket failed", "environment", envID, "error", err)
		return
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE maintenance_state SET ticket_ref = ? WHERE environment_id = ?`, key, envID); err != nil {
		s.logger.Warn("maintenance: recording the change ticket failed", "environment", envID, "error", err)
	}
}

// RunDrain re-runs the drain for an environment already in maintenance and stores its report.
func (s *Service) RunDrain(ctx context.Context, user *auth.User, envID string) (*DrainReport, error) {
	st, err := s.Get(ctx, envID)
	if err != nil {
		return nil, err
	}
	if st == nil {
		return nil, ErrNotActive
	}
	return s.drain(ctx, envID, user)
}

func (s *Service) drain(ctx context.Context, envID string, user *auth.User) (*DrainReport, error) {
	report := s.drainer.Run(ctx, envID, user)
	raw, err := json.Marshal(report)
	if err != nil {
		return nil, fmt.Errorf("encoding the drain report: %w", err)
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE maintenance_state SET drain_report = ?, drained_by_id = ?, drained_by_name = ?, updated_at = ? WHERE environment_id = ?`,
		string(raw), user.ID, user.Username, s.now().Format(time.RFC3339), envID); err != nil {
		return nil, fmt.Errorf("saving the drain report: %w", err)
	}
	s.recordDrain(ctx, envID, report)
	return &report, nil
}

// Exit takes envID out of maintenance and closes its change ticket. It returns the state that ended.
func (s *Service) Exit(ctx context.Context, actor Actor, envID string) (*State, error) {
	prior, err := s.Get(ctx, envID)
	if err != nil {
		return nil, err
	}
	if prior == nil {
		return nil, ErrNotActive
	}
	// Restore runs while the flag is still set, so alerts stay quiet while nodes come back. A
	// failure is reported on the returned state and never keeps the environment in maintenance.
	prior.RestoreReport = s.restore(ctx, prior)
	res, err := s.db.ExecContext(ctx, `DELETE FROM maintenance_state WHERE environment_id = ?`, envID)
	if err != nil {
		return nil, fmt.Errorf("ending maintenance: %w", err)
	}
	s.invalidate()
	if db.RowsAffected(res) == 0 {
		return prior, nil
	}
	s.closeHistory(ctx, envID, actor, prior.RestoreReport)
	if s.tickets != nil && prior.TicketKey != "" {
		t := Ticket{Key: prior.TicketKey, EnvironmentID: envID, EnvironmentName: prior.EnvironmentName, Reason: prior.Reason, Actor: actor.Username}
		if err := s.tickets.Close(ctx, t); err != nil {
			s.logger.Warn("maintenance: closing the change ticket failed", "environment", envID, "error", err)
		}
	}
	return prior, nil
}

// restore undoes the drain an entry recorded, as the operator who ran it. It returns nil when
// the entry never drained or no plugin has anything to restore.
func (s *Service) restore(ctx context.Context, prior *State) *DrainReport {
	if prior.DrainReport == nil || !s.drainer.Available() {
		return nil
	}
	user := &auth.User{ID: prior.DrainedByID, Username: prior.DrainedByName}
	report := s.drainer.Restore(ctx, prior.EnvironmentID, user)
	if len(report.Subjects) == 0 {
		return nil
	}
	if n := report.Failures(); n > 0 {
		s.logger.Warn("maintenance: restoring after the drain failed", "environment", prior.EnvironmentID, "failures", n)
	}
	return &report
}

// ExpireDue ends every maintenance whose end time has passed and returns what it ended.
func (s *Service) ExpireDue(ctx context.Context) []State {
	states, err := s.listLocked(ctx)
	if err != nil {
		s.logger.Warn("maintenance: listing for expiry failed", "error", err)
		return nil
	}
	var ended []State
	now := s.now()
	for _, st := range states {
		if st.Until == "" {
			continue
		}
		t, err := time.Parse(time.RFC3339, st.Until)
		if err != nil || t.After(now) {
			continue
		}
		exited, err := s.Exit(ctx, SystemActor, st.EnvironmentID)
		if err != nil {
			if !errors.Is(err, ErrNotActive) {
				s.logger.Warn("maintenance: ending an expired window failed", "environment", st.EnvironmentID, "error", err)
			}
			continue
		}
		ended = append(ended, *exited)
	}
	return ended
}

// FireWindows starts maintenance for every enabled window whose cron matches this minute. A
// window never fires twice in a minute, and one that finds the environment already in
// maintenance leaves it alone. It returns the states it started.
func (s *Service) FireWindows(ctx context.Context, now time.Time) []State {
	now = now.UTC()
	windows, err := s.allEnabledWindows(ctx)
	if err != nil {
		s.logger.Warn("maintenance: listing windows failed", "error", err)
		return nil
	}
	minute := now.Format("200601021504")
	var started []State
	for _, w := range windows {
		if !cronspec.Matches(w.Cron, now) {
			continue
		}
		res, err := s.db.ExecContext(ctx, `UPDATE maintenance_windows SET last_fired = ? WHERE id = ? AND last_fired <> ?`, minute, w.ID, minute)
		if err != nil {
			s.logger.Warn("maintenance: marking a window fired failed", "window", w.ID, "error", err)
			continue
		}
		if db.RowsAffected(res) == 0 {
			continue
		}
		if cur, err := s.Get(ctx, w.EnvironmentID); err != nil || cur != nil {
			continue
		}
		reason := w.Reason
		if reason == "" {
			reason = w.Name
		}
		until := now.Add(time.Duration(w.DurationMinutes) * time.Minute).Format(time.RFC3339)
		var user *auth.User
		note := ""
		if w.Drain {
			user, note = s.windowDrainUser(ctx, w)
		}
		st, err := s.enter(ctx, SystemActor, user, w.EnvironmentID, EnterRequest{Reason: reason, Until: until, Drain: user != nil}, SourceSchedule, w.ID)
		if err != nil {
			s.logger.Warn("maintenance: starting a scheduled window failed", "window", w.ID, "error", err)
			continue
		}
		if note != "" {
			s.noteHistory(ctx, w.EnvironmentID, note)
			st.DrainSkipped = note
		}
		started = append(started, *st)
	}
	return started
}

const windowColumns = `id, environment_id, name, cron, duration_minutes, reason, enabled, created_by, created_at, drain, created_by_id`

func scanWindow(row interface{ Scan(...any) error }, now time.Time) (Window, error) {
	var w Window
	var enabled, drain int
	if err := row.Scan(&w.ID, &w.EnvironmentID, &w.Name, &w.Cron, &w.DurationMinutes, &w.Reason, &enabled, &w.CreatedBy, &w.CreatedAt, &drain, &w.CreatedByID); err != nil {
		return Window{}, err
	}
	w.Enabled = enabled != 0
	w.Drain = drain != 0
	if w.Enabled {
		if next := cronspec.Next(w.Cron, now); !next.IsZero() {
			w.NextRunAt = next.UTC().Format(time.RFC3339)
		}
	}
	return w, nil
}

func (s *Service) queryWindows(ctx context.Context, where string, args ...any) ([]Window, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+windowColumns+` FROM maintenance_windows `+where+` ORDER BY created_at LIMIT 1000`, args...) // SQL identifier: where is a literal chosen by the two callers below
	if err != nil {
		return nil, fmt.Errorf("listing maintenance windows: %w", err)
	}
	defer rows.Close() //nolint:errcheck // a close failure after a full read changes nothing
	out := []Window{}
	for rows.Next() {
		w, err := scanWindow(rows, s.now())
		if err != nil {
			return nil, fmt.Errorf("scanning maintenance window: %w", err)
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

func (s *Service) allEnabledWindows(ctx context.Context) ([]Window, error) {
	return s.queryWindows(ctx, `WHERE enabled = 1`)
}

// Windows lists the scheduled windows of envID.
func (s *Service) Windows(ctx context.Context, envID string) ([]Window, error) {
	return s.queryWindows(ctx, `WHERE environment_id = ?`, envID)
}

// CreateWindow validates and stores a scheduled window for envID.
func (s *Service) CreateWindow(ctx context.Context, actor Actor, envID string, req WindowRequest) (*Window, error) {
	if _, err := s.envName(ctx, envID); err != nil {
		return nil, err
	}
	if !cronspec.Valid(strings.TrimSpace(req.Cron)) {
		return nil, ErrInvalidCron
	}
	if req.DurationMinutes < 1 || req.DurationMinutes > maxWindowMinutes {
		return nil, ErrInvalidLength
	}
	if len([]rune(req.Reason)) > MaxReasonLength {
		return nil, ErrReasonTooLong
	}
	id := xid.New().String()
	stamp := s.now().Format(time.RFC3339)
	enabled := 0
	if req.Enabled {
		enabled = 1
	}
	drain := 0
	if req.Drain {
		drain = 1
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO maintenance_windows
		(id, environment_id, name, cron, duration_minutes, reason, enabled, created_by, last_fired, created_at, updated_at, drain, created_by_id)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, '', ?, ?, ?, ?)`,
		id, envID, strings.TrimSpace(req.Name), strings.TrimSpace(req.Cron), req.DurationMinutes, strings.TrimSpace(req.Reason), enabled, actor.Username, stamp, stamp, drain, actor.ID); err != nil {
		return nil, fmt.Errorf("saving maintenance window: %w", err)
	}
	w, err := scanWindow(s.db.QueryRowContext(ctx, `SELECT `+windowColumns+` FROM maintenance_windows WHERE id = ?`, id), s.now())
	if err != nil {
		return nil, fmt.Errorf("reading maintenance window: %w", err)
	}
	return &w, nil
}

// DeleteWindow removes one window of envID.
func (s *Service) DeleteWindow(ctx context.Context, envID, id string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM maintenance_windows WHERE id = ? AND environment_id = ?`, id, envID)
	if err != nil {
		return fmt.Errorf("deleting maintenance window: %w", err)
	}
	if db.RowsAffected(res) == 0 {
		return ErrWindowNotFound
	}
	return nil
}
