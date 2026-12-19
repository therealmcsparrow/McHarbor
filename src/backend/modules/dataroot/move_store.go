// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package dataroot

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/rs/xid"

	dr "github.com/therealmcsparrow/mcharbor/core/contracts/dataroot"
	coredb "github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

// Move states. Only running holds the environment (a second move and a root change are refused):
// it lasts while any item moves or is in its health window. waiting only has old copies in grace.
const (
	MoveRunning   = "running"
	MoveWaiting   = "waiting"
	MoveDone      = "done"
	MoveFailed    = "failed"
	MoveCancelled = "cancelled"
)

// Item phases are the DB side of a move item (the agent journal keeps its own, in wire.go), in the
// order the engine walks them (§ 8.1); done, rolled_back, kept and failed end it.
const (
	ItemPending    = "pending"
	ItemStopping   = "stopping"
	ItemCopied     = "copied"
	ItemVerified   = "verified"
	ItemSwitching  = "switching"
	ItemSwitched   = "switched"
	ItemHealthy    = "healthy"
	ItemGrace      = "grace"
	ItemBackingUp  = "backing_up"
	ItemDeleting   = "deleting"
	ItemDone       = "done"
	ItemRolledBack = "rolled_back"
	ItemKept       = "kept"
	ItemFailed     = "failed"
)

var moveStates = map[string]bool{MoveRunning: true, MoveWaiting: true, MoveDone: true, MoveFailed: true, MoveCancelled: true}

var itemPhases = map[string]bool{
	ItemPending: true, ItemStopping: true, ItemCopied: true, ItemVerified: true, ItemSwitching: true,
	ItemSwitched: true, ItemHealthy: true, ItemGrace: true, ItemBackingUp: true, ItemDeleting: true,
	ItemDone: true, ItemRolledBack: true, ItemKept: true, ItemFailed: true,
}

// ErrMoveRunning reports an environment that already has an open move; the handler answers 409.
var ErrMoveRunning = errors.New("a data root move is already running on this environment")

// ErrMoveNotFound reports an unknown move id.
var ErrMoveNotFound = errors.New("data root move not found")

// ErrMoveItemNotFound reports an unknown move item id.
var ErrMoveItemNotFound = errors.New("data root move item not found")

// ErrNoMoveItems reports a move request with nothing ticked.
var ErrNoMoveItems = errors.New("a data root move needs at least one workload")

// ErrInvalidMoveState reports a state outside the closed set.
var ErrInvalidMoveState = errors.New("invalid data root move state")

// ErrInvalidPhase reports a phase outside the closed set.
var ErrInvalidPhase = errors.New("invalid data root move phase")

// ErrPhaseConflict reports an item that is no longer in the phase the caller expected, so two
// drivers (engine and recovery job) can never both advance the same item.
var ErrPhaseConflict = errors.New("data root move item changed phase underneath the caller")

// Move is one requested relocation of an environment's root.
type Move struct {
	ID            string
	EnvironmentID string
	FromRoot      string
	ToRoot        string
	State         string
	GraceHours    int
	RequestedBy   string
	// HostSelf is the requester's host_self.manage decision when the move started; a workload
	// whose repoint reaches McHarbor's own host moves, and rolls back, only when it allowed that.
	HostSelf   bool
	CreatedAt  string
	UpdatedAt  string
	FinishedAt string
}

// MoveItem is one ticked workload inside a move; HealthUntil and DeleteAfter are RFC 3339 UTC
// or empty, so they compare as strings.
type MoveItem struct {
	ID             string
	MoveID         string
	EnvironmentID  string
	Seq            int
	Kind           string
	Ref            string
	Name           string
	OldPath        string
	NewPath        string
	Bytes          int64
	Phase          string
	HealthUntil    string
	DeleteAfter    string
	BackupRunID    string
	ManifestSHA256 string
	ErrorCode      string
	ErrorDetail    string
	// BackupPlanIDs are the comma-separated backup plans of the containers binding OldPath, read
	// before the repoint recreates them under new IDs; BackupPlansUnknown when the lookup failed.
	BackupPlanIDs string
	// CopyNotes is the copy's report as JSON {stripped, warnings}: files whose file capability or
	// setuid/setgid bit the agent dropped, and its warnings; empty when it had nothing to say.
	CopyNotes string
	// HealthErrorSince is when the current unbroken run of health-check errors began (RFC 3339 UTC),
	// empty while samples are answered; 24 h of it keeps the item (health_unknown).
	HealthErrorSince string
	// LabelNS and LabelKey name a plugin item's kind in the plugin's own i18n namespace, stored at
	// start so they outlive the plugin; empty for a host workload.
	LabelNS   string
	LabelKey  string
	CreatedAt string
	UpdatedAt string
}

// MoveStore is the data layer of the move: moves and their items.
type MoveStore struct {
	db *sql.DB
}

// NewMoveStore returns a MoveStore over db.
func NewMoveStore(db *sql.DB) *MoveStore { return &MoveStore{db: db} }

const moveColumns = `id, environment_id, from_root, to_root, state, grace_hours, requested_by, created_at, updated_at, finished_at, host_self`

const itemColumns = `id, move_id, environment_id, seq, kind, ref, name, old_path, new_path, bytes, phase, health_until,
	delete_after, backup_run_id, manifest_sha256, error_code, error_detail, created_at, updated_at, backup_plan_ids, copy_notes, health_error_since, label_ns, label_key`

func scanMove(row interface{ Scan(...any) error }) (Move, error) {
	var m Move
	err := row.Scan(&m.ID, &m.EnvironmentID, &m.FromRoot, &m.ToRoot, &m.State, &m.GraceHours, &m.RequestedBy,
		&m.CreatedAt, &m.UpdatedAt, &m.FinishedAt, &m.HostSelf)
	return m, err
}

func scanItem(row interface{ Scan(...any) error }) (MoveItem, error) {
	var it MoveItem
	err := row.Scan(&it.ID, &it.MoveID, &it.EnvironmentID, &it.Seq, &it.Kind, &it.Ref, &it.Name, &it.OldPath, &it.NewPath,
		&it.Bytes, &it.Phase, &it.HealthUntil, &it.DeleteAfter, &it.BackupRunID, &it.ManifestSHA256, &it.ErrorCode,
		&it.ErrorDetail, &it.CreatedAt, &it.UpdatedAt, &it.BackupPlanIDs, &it.CopyNotes, &it.HealthErrorSince, &it.LabelNS, &it.LabelKey)
	return it, err
}

// CreateMove stores m as running with its items pending, in request order, in one transaction;
// it refuses with ErrMoveRunning while the environment has a running move.
func (s *MoveStore) CreateMove(ctx context.Context, m Move, items []MoveItem) (Move, []MoveItem, error) {
	if m.GraceHours < 0 || m.GraceHours > MaxGraceHours {
		return Move{}, nil, ErrInvalidGrace
	}
	if len(items) == 0 {
		return Move{}, nil, ErrNoMoveItems
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Move{}, nil, fmt.Errorf("starting a data root move: %w", err)
	}
	defer closeutil.Rollback(tx)
	var open int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM data_root_moves WHERE environment_id = ? AND state = ?`,
		m.EnvironmentID, MoveRunning).Scan(&open); err != nil {
		return Move{}, nil, fmt.Errorf("checking open data root moves: %w", err)
	}
	if open > 0 {
		return Move{}, nil, ErrMoveRunning
	}
	ts := now()
	m.ID, m.State, m.CreatedAt, m.UpdatedAt, m.FinishedAt = xid.New().String(), MoveRunning, ts, ts, ""
	if _, err := tx.ExecContext(ctx, `INSERT INTO data_root_moves (`+moveColumns+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		m.ID, m.EnvironmentID, m.FromRoot, m.ToRoot, m.State, m.GraceHours, m.RequestedBy, ts, ts, "", m.HostSelf); err != nil {
		return Move{}, nil, fmt.Errorf("storing a data root move: %w", err)
	}
	out := make([]MoveItem, 0, len(items))
	for i, it := range items {
		it.ID, it.MoveID, it.EnvironmentID, it.Seq, it.Phase = xid.New().String(), m.ID, m.EnvironmentID, i, ItemPending
		it.HealthUntil, it.DeleteAfter, it.BackupRunID, it.ManifestSHA256, it.ErrorCode, it.ErrorDetail = "", "", "", "", "", ""
		it.BackupPlanIDs, it.CopyNotes, it.HealthErrorSince = "", "", ""
		it.CreatedAt, it.UpdatedAt = ts, ts
		if err := insertItem(ctx, tx, it); err != nil {
			return Move{}, nil, err
		}
		out = append(out, it)
	}
	if err := tx.Commit(); err != nil {
		return Move{}, nil, fmt.Errorf("committing a data root move: %w", err)
	}
	return m, out, nil
}

func insertItem(ctx context.Context, tx *sql.Tx, it MoveItem) error {
	if _, err := tx.ExecContext(ctx, `INSERT INTO data_root_move_items (`+itemColumns+`)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		it.ID, it.MoveID, it.EnvironmentID, it.Seq, it.Kind, it.Ref, it.Name, it.OldPath, it.NewPath, it.Bytes, it.Phase,
		it.HealthUntil, it.DeleteAfter, it.BackupRunID, it.ManifestSHA256, it.ErrorCode, it.ErrorDetail, it.CreatedAt, it.UpdatedAt, it.BackupPlanIDs, it.CopyNotes, it.HealthErrorSince,
		it.LabelNS, it.LabelKey); err != nil {
		return fmt.Errorf("storing data root move item %s: %w", it.Name, err)
	}
	return nil
}

// Move returns one move, or ErrMoveNotFound.
func (s *MoveStore) Move(ctx context.Context, id string) (Move, error) {
	m, err := scanMove(s.db.QueryRowContext(ctx, `SELECT `+moveColumns+` FROM data_root_moves WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Move{}, ErrMoveNotFound
	}
	if err != nil {
		return Move{}, fmt.Errorf("reading data root move %s: %w", id, err)
	}
	return m, nil
}

// ActiveMove returns envID's running move; the PUT of a root answers 409 while one exists. A move
// whose items are all in grace (waiting) does not hold the environment.
func (s *MoveStore) ActiveMove(ctx context.Context, envID string) (Move, bool, error) {
	m, err := scanMove(s.db.QueryRowContext(ctx, `SELECT `+moveColumns+` FROM data_root_moves
		WHERE environment_id = ? AND state = ? ORDER BY created_at DESC, id DESC LIMIT 1`, envID, MoveRunning))
	if errors.Is(err, sql.ErrNoRows) {
		return Move{}, false, nil
	}
	if err != nil {
		return Move{}, false, fmt.Errorf("reading the open data root move of %s: %w", envID, err)
	}
	return m, true, nil
}

// MovingWorkloads returns the workloads of every running move on envID, whatever their phase: a running
// move holds them all until it ends. It is the dataroot.MoveActivity an environment migration checks.
func (s *MoveStore) MovingWorkloads(ctx context.Context, envID string) ([]dr.Workload, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT i.kind, i.ref, i.name FROM data_root_move_items i
		JOIN data_root_moves m ON m.id = i.move_id
		WHERE m.environment_id = ? AND m.state = ? ORDER BY i.seq LIMIT 1000`, envID, MoveRunning)
	if err != nil {
		return nil, fmt.Errorf("listing the workloads of running data root moves: %w", err)
	}
	defer func() { closeutil.Report(rows.Close(), "rows") }()
	var out []dr.Workload
	for rows.Next() {
		var w dr.Workload
		if err := rows.Scan(&w.Kind, &w.Ref, &w.Name); err != nil {
			return nil, fmt.Errorf("reading a moving workload: %w", err)
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

// ListMoves returns one page of envID's moves, newest first, with the total count; page is
// 1-based and perPage is clamped to 1..1000 like response.ParsePagination.
func (s *MoveStore) ListMoves(ctx context.Context, envID string, page, perPage int) ([]Move, int, error) {
	if page < 1 {
		page = 1
	}
	if perPage < 1 || perPage > 1000 {
		perPage = 25
	}
	var total int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM data_root_moves WHERE environment_id = ?`, envID).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("counting data root moves of %s: %w", envID, err)
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+moveColumns+` FROM data_root_moves WHERE environment_id = ?
		ORDER BY created_at DESC, id DESC LIMIT ? OFFSET ?`, envID, perPage, (page-1)*perPage)
	if err != nil {
		return nil, 0, fmt.Errorf("listing data root moves of %s: %w", envID, err)
	}
	defer func() { closeutil.Report(rows.Close(), "rows") }()
	var out []Move
	for rows.Next() {
		m, err := scanMove(rows)
		if err != nil {
			return nil, 0, fmt.Errorf("reading a data root move: %w", err)
		}
		out = append(out, m)
	}
	return out, total, rows.Err()
}

// SetMoveState moves a move to state and stamps finished_at when the state ends it.
func (s *MoveStore) SetMoveState(ctx context.Context, id, state string) error {
	if !moveStates[state] {
		return ErrInvalidMoveState
	}
	ts := now()
	finished := ""
	if state != MoveRunning && state != MoveWaiting {
		finished = ts
	}
	res, err := s.db.ExecContext(ctx, `UPDATE data_root_moves SET state = ?, finished_at = ?, updated_at = ? WHERE id = ?`, state, finished, ts, id)
	if err != nil {
		return fmt.Errorf("updating data root move %s: %w", id, err)
	}
	if coredb.RowsAffected(res) == 0 {
		return ErrMoveNotFound
	}
	return nil
}

// Item returns one move item, or ErrMoveItemNotFound.
func (s *MoveStore) Item(ctx context.Context, id string) (MoveItem, error) {
	it, err := scanItem(s.db.QueryRowContext(ctx, `SELECT `+itemColumns+` FROM data_root_move_items WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return MoveItem{}, ErrMoveItemNotFound
	}
	if err != nil {
		return MoveItem{}, fmt.Errorf("reading data root move item %s: %w", id, err)
	}
	return it, nil
}

// Items returns a move's items in the order they were ticked.
func (s *MoveStore) Items(ctx context.Context, moveID string) ([]MoveItem, error) {
	return s.queryItems(ctx, `SELECT `+itemColumns+` FROM data_root_move_items WHERE move_id = ? ORDER BY seq LIMIT 1000`, moveID)
}

// OpenMoves returns every running or waiting move, oldest first, for the recovery job.
func (s *MoveStore) OpenMoves(ctx context.Context) ([]Move, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+moveColumns+` FROM data_root_moves WHERE state IN (?, ?)
		ORDER BY created_at, id LIMIT 1000`, MoveRunning, MoveWaiting)
	if err != nil {
		return nil, fmt.Errorf("listing open data root moves: %w", err)
	}
	defer func() { closeutil.Report(rows.Close(), "rows") }()
	var out []Move
	for rows.Next() {
		m, err := scanMove(rows)
		if err != nil {
			return nil, fmt.Errorf("reading a data root move: %w", err)
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// OpenItems returns every item not in a terminal phase, oldest move first, for the recovery job.
func (s *MoveStore) OpenItems(ctx context.Context) ([]MoveItem, error) {
	return s.queryItems(ctx, `SELECT `+itemColumns+` FROM data_root_move_items WHERE phase NOT IN (?, ?, ?, ?)
		ORDER BY created_at, move_id, seq LIMIT 1000`, ItemDone, ItemRolledBack, ItemKept, ItemFailed)
}

// oldCopyWhere selects the items whose old copy is still on disk after the switch: from switched
// until it is deleted, and a failed item the DB saw switched (health_until is set only then and
// cleared once a rollback has pointed the workload back).
const oldCopyWhere = `(phase IN (?, ?, ?, ?, ?, ?) OR (phase = ? AND health_until <> ''))`

func oldCopyArgs() []any {
	return []any{ItemSwitched, ItemHealthy, ItemGrace, ItemBackingUp, ItemDeleting, ItemKept, ItemFailed}
}

// HoldsOldCopy reports whether it still has an old copy on disk, the same rule OldCopies lists by.
func (it MoveItem) HoldsOldCopy() bool {
	switch it.Phase {
	case ItemSwitched, ItemHealthy, ItemGrace, ItemBackingUp, ItemDeleting, ItemKept:
		return true
	case ItemFailed:
		return it.HealthUntil != ""
	}
	return false
}

// OldCopies returns one page of envID's items that still hold an old copy, across every move,
// newest move first and in tick order within a move, with the total; page is 1-based.
func (s *MoveStore) OldCopies(ctx context.Context, envID string, page, perPage int) ([]MoveItem, int, error) {
	if page < 1 {
		page = 1
	}
	if perPage < 1 || perPage > 1000 {
		perPage = 25
	}
	args := append([]any{envID}, oldCopyArgs()...)
	var total int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM data_root_move_items WHERE environment_id = ? AND `+oldCopyWhere, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("counting old copies of %s: %w", envID, err)
	}
	items, err := s.queryItems(ctx, `SELECT `+itemColumns+` FROM data_root_move_items i WHERE environment_id = ? AND `+oldCopyWhere+`
		ORDER BY (SELECT m.created_at FROM data_root_moves m WHERE m.id = i.move_id) DESC, move_id DESC, seq LIMIT ? OFFSET ?`,
		append(args, perPage, (page-1)*perPage)...)
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// DueDeletes returns items in grace whose delete_after has passed at now; kept items never are.
func (s *MoveStore) DueDeletes(ctx context.Context, at time.Time) ([]MoveItem, error) {
	return s.queryItems(ctx, `SELECT `+itemColumns+` FROM data_root_move_items WHERE phase = ? AND delete_after <> '' AND delete_after <= ?
		ORDER BY delete_after LIMIT 1000`, ItemGrace, at.UTC().Format(time.RFC3339))
}

func (s *MoveStore) queryItems(ctx context.Context, query string, args ...any) ([]MoveItem, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("listing data root move items: %w", err)
	}
	defer func() { closeutil.Report(rows.Close(), "rows") }()
	var out []MoveItem
	for rows.Next() {
		it, err := scanItem(rows)
		if err != nil {
			return nil, fmt.Errorf("reading a data root move item: %w", err)
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// SetItemPhase advances an item from one phase to another only if it is still in from, applying
// mut to the mutable fields first; identity and phase stay the store's, whatever mut writes.
func (s *MoveStore) SetItemPhase(ctx context.Context, id, from, to string, mut func(*MoveItem)) (MoveItem, error) {
	if !itemPhases[from] || !itemPhases[to] {
		return MoveItem{}, ErrInvalidPhase
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return MoveItem{}, fmt.Errorf("updating data root move item %s: %w", id, err)
	}
	defer closeutil.Rollback(tx)
	cur, err := scanItem(tx.QueryRowContext(ctx, `SELECT `+itemColumns+` FROM data_root_move_items WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return MoveItem{}, ErrMoveItemNotFound
	}
	if err != nil {
		return MoveItem{}, fmt.Errorf("reading data root move item %s: %w", id, err)
	}
	if cur.Phase != from {
		return MoveItem{}, ErrPhaseConflict
	}
	next := cur
	if mut != nil {
		mut(&next)
	}
	next.ID, next.MoveID, next.EnvironmentID, next.Seq, next.CreatedAt = cur.ID, cur.MoveID, cur.EnvironmentID, cur.Seq, cur.CreatedAt
	next.Phase, next.UpdatedAt = to, now()
	res, err := tx.ExecContext(ctx, `UPDATE data_root_move_items SET kind = ?, ref = ?, name = ?, old_path = ?, new_path = ?,
		bytes = ?, phase = ?, health_until = ?, delete_after = ?, backup_run_id = ?, manifest_sha256 = ?, error_code = ?,
		error_detail = ?, backup_plan_ids = ?, copy_notes = ?, health_error_since = ?, updated_at = ? WHERE id = ? AND phase = ?`,
		next.Kind, next.Ref, next.Name, next.OldPath, next.NewPath, next.Bytes, next.Phase, next.HealthUntil, next.DeleteAfter,
		next.BackupRunID, next.ManifestSHA256, next.ErrorCode, next.ErrorDetail, next.BackupPlanIDs, next.CopyNotes, next.HealthErrorSince, next.UpdatedAt, id, from)
	if err != nil {
		return MoveItem{}, fmt.Errorf("updating data root move item %s: %w", id, err)
	}
	if coredb.RowsAffected(res) == 0 {
		return MoveItem{}, ErrPhaseConflict
	}
	if err := tx.Commit(); err != nil {
		return MoveItem{}, fmt.Errorf("committing data root move item %s: %w", id, err)
	}
	return next, nil
}
