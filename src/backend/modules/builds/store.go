// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package builds

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/rs/xid"

	coredb "github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

// ErrNotFound reports a definition, run or builder that does not exist.
var ErrNotFound = errors.New("not found")

// ErrNameTaken reports a definition name already in use.
var ErrNameTaken = errors.New("a build definition with that name already exists")

// maxLogBytes caps a stored run log; the tail is kept, since the end of a
// build log is where its failure is.
const maxLogBytes = 1 << 20

// Store is the data layer of the builds module.
type Store struct {
	db *sql.DB
}

// NewStore returns a Store over db.
func NewStore(db *sql.DB) *Store { return &Store{db: db} }

func now() string { return time.Now().UTC().Format(time.RFC3339) }

const definitionColumns = `id, name, repo_url, git_ref, git_username, git_token_ref, context_path, dockerfile_path,
	build_target, build_args, platforms, tag_templates, repository, push, no_cache, COALESCE(builder_env_id, ''),
	schedule, schedule_enabled, webhook_secret, COALESCE(last_run_at, ''), last_status, created_by, created_at, updated_at, redeploy_stacks, created_by_id, builder, plan_network`

// storedDefinition is a definition plus the encrypted webhook secret, which
// never leaves the service.
type storedDefinition struct {
	Definition
	webhookSecret string
	// pinSHA, when set, is the pushed commit a webhook build checks out in
	// place of the ref's current head.
	pinSHA string
	// creatorID is the creating user's id, which an unattended redeploy is
	// authorised as; the username in CreatedBy can be renamed or reused.
	creatorID string
}

func scanDefinition(row interface{ Scan(...any) error }) (*storedDefinition, error) {
	var d storedDefinition
	var args, platforms, tags string
	var push, noCache, schedEnabled, redeploy, planNetwork int
	if err := row.Scan(&d.ID, &d.Name, &d.RepoURL, &d.Ref, &d.GitUsername, &d.GitTokenRef, &d.ContextPath, &d.DockerfilePath,
		&d.Target, &args, &platforms, &tags, &d.Repository, &push, &noCache, &d.BuilderEnvironmentID,
		&d.Schedule, &schedEnabled, &d.webhookSecret, &d.LastRunAt, &d.LastStatus, &d.CreatedBy, &d.CreatedAt, &d.UpdatedAt, &redeploy, &d.creatorID, &d.Builder, &planNetwork); err != nil {
		return nil, err
	}
	d.Push, d.NoCache, d.ScheduleEnabled = push == 1, noCache == 1, schedEnabled == 1
	d.PlanNetwork = planNetwork == 1
	d.RedeployStacks = redeploy == 1
	d.WebhookConfigured = d.webhookSecret != ""
	d.BuildArgs = map[string]string{}
	d.Platforms = []string{}
	d.TagTemplates = []string{}
	for _, f := range []struct {
		raw    string
		target any
	}{{args, &d.BuildArgs}, {platforms, &d.Platforms}, {tags, &d.TagTemplates}} {
		if err := decodeJSON(f.raw, f.target); err != nil {
			// The row itself was read: it comes back with the error so a sweep can name it and go on.
			return &d, fmt.Errorf("%w: %w", errCorruptDefinition, err)
		}
	}
	return &d, nil
}

// errCorruptDefinition marks a stored definition whose JSON columns cannot be decoded; the definition
// scanDefinition returns with it still carries its id and name.
var errCorruptDefinition = errors.New("a stored build definition is corrupt")

func decodeJSON(raw string, target any) error {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	if err := json.Unmarshal([]byte(raw), target); err != nil {
		return fmt.Errorf("decoding stored build field: %w", err)
	}
	return nil
}

func encodeJSON(v any) (string, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return "", fmt.Errorf("encoding build field: %w", err)
	}
	return string(b), nil
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// ListDefinitions returns every definition, newest name first.
func (s *Store) ListDefinitions(ctx context.Context) ([]Definition, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+definitionColumns+` FROM build_definitions ORDER BY name ASC LIMIT 1000`)
	if err != nil {
		return nil, fmt.Errorf("listing build definitions: %w", err)
	}
	defer func() { closeutil.Report(rows.Close(), "rows") }()
	out := []Definition{}
	for rows.Next() {
		d, err := scanDefinition(rows)
		if err != nil {
			return nil, fmt.Errorf("reading build definition: %w", err)
		}
		out = append(out, d.Definition)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("listing build definitions: %w", err)
	}
	return out, nil
}

// definitionsAfter returns up to limit definitions whose id sorts after afterID, in id order, so a
// sweep over every definition can page past any cap. A definition whose stored JSON cannot be decoded
// comes back in corrupt (id, name and builder only), so a sweep can report it and still move on; last
// is the id of the final row read, whichever list it landed in.
func (s *Store) definitionsAfter(ctx context.Context, afterID string, limit int) (page, corrupt []Definition, last string, err error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+definitionColumns+` FROM build_definitions WHERE id > ? ORDER BY id ASC LIMIT ?`, afterID, limit)
	if err != nil {
		return nil, nil, "", fmt.Errorf("paging build definitions: %w", err)
	}
	defer func() { closeutil.Report(rows.Close(), "rows") }()
	for rows.Next() {
		d, err := scanDefinition(rows)
		switch {
		case errors.Is(err, errCorruptDefinition):
			corrupt = append(corrupt, d.Definition)
		case err != nil:
			return nil, nil, "", fmt.Errorf("reading build definition: %w", err)
		default:
			page = append(page, d.Definition)
		}
		last = d.ID
	}
	if err := rows.Err(); err != nil {
		return nil, nil, "", fmt.Errorf("paging build definitions: %w", err)
	}
	return page, corrupt, last, nil
}

// scheduledDefinitions lists definitions with an enabled schedule.
func (s *Store) scheduledDefinitions(ctx context.Context) ([]storedDefinition, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+definitionColumns+` FROM build_definitions WHERE schedule_enabled = 1 AND schedule != '' LIMIT 1000`)
	if err != nil {
		return nil, fmt.Errorf("listing scheduled builds: %w", err)
	}
	defer func() { closeutil.Report(rows.Close(), "rows") }()
	var out []storedDefinition
	for rows.Next() {
		d, err := scanDefinition(rows)
		if err != nil {
			return nil, fmt.Errorf("reading build definition: %w", err)
		}
		out = append(out, *d)
	}
	return out, rows.Err()
}

// definition loads one definition with its stored secret, or ErrNotFound.
func (s *Store) definition(ctx context.Context, id string) (*storedDefinition, error) {
	d, err := scanDefinition(s.db.QueryRowContext(ctx, `SELECT `+definitionColumns+` FROM build_definitions WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("loading build definition %s: %w", id, err)
	}
	return d, nil
}

// DefinitionEnvironment returns a definition's builder environment for the
// route's environment pin; found is false for a missing row.
func (s *Store) DefinitionEnvironment(ctx context.Context, id string) (string, bool, error) {
	var env sql.NullString
	err := s.db.QueryRowContext(ctx, `SELECT builder_env_id FROM build_definitions WHERE id = ?`, id).Scan(&env)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("resolving build definition environment: %w", err)
	}
	return env.String, true, nil
}

// RunEnvironment returns a run's builder environment for the route's pin.
func (s *Store) RunEnvironment(ctx context.Context, id string) (string, bool, error) {
	var env string
	err := s.db.QueryRowContext(ctx, `SELECT environment_id FROM build_runs WHERE id = ?`, id).Scan(&env)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("resolving build run environment: %w", err)
	}
	return env, true, nil
}

func (s *Store) nameTaken(ctx context.Context, name, exceptID string) (bool, error) {
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM build_definitions WHERE name = ? AND id != ?`, name, exceptID).Scan(&n); err != nil {
		return false, fmt.Errorf("checking build definition name: %w", err)
	}
	return n > 0, nil
}

// CreateDefinition inserts a validated definition.
func (s *Store) CreateDefinition(ctx context.Context, in DefinitionInput, createdByID, createdBy string) (*Definition, error) {
	taken, err := s.nameTaken(ctx, in.Name, "")
	if err != nil {
		return nil, err
	}
	if taken {
		return nil, ErrNameTaken
	}
	args, platforms, tags, err := encodeInput(in)
	if err != nil {
		return nil, err
	}
	id, ts := xid.New().String(), now()
	if _, err := s.db.ExecContext(ctx, `INSERT INTO build_definitions (id, name, repo_url, git_ref, git_username, git_token_ref,
		context_path, dockerfile_path, build_target, build_args, platforms, tag_templates, repository, push, no_cache,
		builder_env_id, schedule, schedule_enabled, redeploy_stacks, created_by, created_by_id, created_at, updated_at, builder, plan_network)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, in.Name, in.RepoURL, in.Ref, in.GitUsername, in.GitTokenRef, in.ContextPath, in.DockerfilePath, in.Target,
		args, platforms, tags, in.Repository, boolInt(in.Push), boolInt(in.NoCache), in.BuilderEnvironmentID,
		in.Schedule, boolInt(in.ScheduleEnabled), boolInt(in.RedeployStacks), createdBy, createdByID, ts, ts, in.Builder, boolInt(in.PlanNetwork)); err != nil {
		return nil, fmt.Errorf("creating build definition: %w", err)
	}
	d, err := s.definition(ctx, id)
	if err != nil {
		return nil, err
	}
	return &d.Definition, nil
}

// UpdateDefinition replaces every editable field of id.
func (s *Store) UpdateDefinition(ctx context.Context, id string, in DefinitionInput) (*Definition, error) {
	taken, err := s.nameTaken(ctx, in.Name, id)
	if err != nil {
		return nil, err
	}
	if taken {
		return nil, ErrNameTaken
	}
	args, platforms, tags, err := encodeInput(in)
	if err != nil {
		return nil, err
	}
	res, err := s.db.ExecContext(ctx, `UPDATE build_definitions SET name = ?, repo_url = ?, git_ref = ?, git_username = ?,
		git_token_ref = ?, context_path = ?, dockerfile_path = ?, build_target = ?, build_args = ?, platforms = ?,
		tag_templates = ?, repository = ?, push = ?, no_cache = ?, builder_env_id = ?, schedule = ?, schedule_enabled = ?,
		redeploy_stacks = ?, updated_at = ?, builder = ?, plan_network = ? WHERE id = ?`,
		in.Name, in.RepoURL, in.Ref, in.GitUsername, in.GitTokenRef, in.ContextPath, in.DockerfilePath, in.Target,
		args, platforms, tags, in.Repository, boolInt(in.Push), boolInt(in.NoCache), in.BuilderEnvironmentID,
		in.Schedule, boolInt(in.ScheduleEnabled), boolInt(in.RedeployStacks), now(), in.Builder, boolInt(in.PlanNetwork), id)
	if err != nil {
		return nil, fmt.Errorf("updating build definition: %w", err)
	}
	if coredb.RowsAffected(res) == 0 {
		return nil, ErrNotFound
	}
	d, err := s.definition(ctx, id)
	if err != nil {
		return nil, err
	}
	return &d.Definition, nil
}

func encodeInput(in DefinitionInput) (string, string, string, error) {
	args, err := encodeJSON(in.BuildArgs)
	if err != nil {
		return "", "", "", err
	}
	platforms, err := encodeJSON(in.Platforms)
	if err != nil {
		return "", "", "", err
	}
	tags, err := encodeJSON(in.TagTemplates)
	if err != nil {
		return "", "", "", err
	}
	return args, platforms, tags, nil
}

// DeleteDefinition removes id; its runs go with it through the foreign key.
func (s *Store) DeleteDefinition(ctx context.Context, id string) error {
	return withTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM build_runs WHERE definition_id = ?`, id); err != nil {
			return fmt.Errorf("deleting build runs: %w", err)
		}
		res, err := tx.ExecContext(ctx, `DELETE FROM build_definitions WHERE id = ?`, id)
		if err != nil {
			return fmt.Errorf("deleting build definition: %w", err)
		}
		if coredb.RowsAffected(res) == 0 {
			return ErrNotFound
		}
		return nil
	})
}

// setWebhookSecret stores an already-encrypted secret, or clears it with "".
func (s *Store) setWebhookSecret(ctx context.Context, id, stored string) error {
	res, err := s.db.ExecContext(ctx, `UPDATE build_definitions SET webhook_secret = ?, updated_at = ? WHERE id = ?`, stored, now(), id)
	if err != nil {
		return fmt.Errorf("storing webhook secret: %w", err)
	}
	if coredb.RowsAffected(res) == 0 {
		return ErrNotFound
	}
	return nil
}

// ListBuilders returns every flagged builder.
func (s *Store) ListBuilders(ctx context.Context) ([]Builder, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, environment_id, created_by, created_at FROM build_builders ORDER BY created_at ASC LIMIT 1000`)
	if err != nil {
		return nil, fmt.Errorf("listing builders: %w", err)
	}
	defer func() { closeutil.Report(rows.Close(), "rows") }()
	out := []Builder{}
	for rows.Next() {
		var b Builder
		if err := rows.Scan(&b.ID, &b.EnvironmentID, &b.CreatedBy, &b.CreatedAt); err != nil {
			return nil, fmt.Errorf("reading builder: %w", err)
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// IsBuilder reports whether envID is flagged.
func (s *Store) IsBuilder(ctx context.Context, envID string) (bool, error) {
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM build_builders WHERE environment_id = ?`, envID).Scan(&n); err != nil {
		return false, fmt.Errorf("checking builder flag: %w", err)
	}
	return n > 0, nil
}

// FlagBuilder marks envID as a builder; flagging twice is not an error.
func (s *Store) FlagBuilder(ctx context.Context, envID, by string) (*Builder, error) {
	ts := now()
	if _, err := s.db.ExecContext(ctx, `INSERT INTO build_builders (id, environment_id, created_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?) ON CONFLICT(environment_id) DO NOTHING`, xid.New().String(), envID, by, ts, ts); err != nil {
		return nil, fmt.Errorf("flagging builder: %w", err)
	}
	var b Builder
	if err := s.db.QueryRowContext(ctx, `SELECT id, environment_id, created_by, created_at FROM build_builders WHERE environment_id = ?`, envID).
		Scan(&b.ID, &b.EnvironmentID, &b.CreatedBy, &b.CreatedAt); err != nil {
		return nil, fmt.Errorf("reading builder: %w", err)
	}
	return &b, nil
}

// UnflagBuilder removes the flag from envID.
func (s *Store) UnflagBuilder(ctx context.Context, envID string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM build_builders WHERE environment_id = ?`, envID)
	if err != nil {
		return fmt.Errorf("removing builder flag: %w", err)
	}
	if coredb.RowsAffected(res) == 0 {
		return ErrNotFound
	}
	return nil
}

const runColumns = `r.id, r.definition_id, COALESCE(d.name, ''), r.environment_id, r.status, r.trigger_kind, r.git_ref,
	r.commit_sha, r.image_refs, r.image_digest, r.sbom_id, r.sbom_error, r.spdx_sbom_id, r.spdx_sbom_error, r.redeploy_report, r.error, r.cancel_requested, r.started_by,
	COALESCE(r.started_at, ''), COALESCE(r.finished_at, ''), r.created_at, r.updated_at`

func scanRun(row interface{ Scan(...any) error }) (*Run, error) {
	var r Run
	var refs, redeploys string
	var cancel int
	if err := row.Scan(&r.ID, &r.DefinitionID, &r.DefinitionName, &r.EnvironmentID, &r.Status, &r.Trigger, &r.Ref,
		&r.CommitSHA, &refs, &r.ImageDigest, &r.SBOMID, &r.SBOMError, &r.SPDXSBOMID, &r.SPDXSBOMError, &redeploys, &r.Error, &cancel, &r.StartedBy, &r.StartedAt, &r.FinishedAt,
		&r.CreatedAt, &r.UpdatedAt); err != nil {
		return nil, err
	}
	r.CancelRequested = cancel == 1
	r.ImageRefs = []string{}
	if err := decodeJSON(refs, &r.ImageRefs); err != nil {
		return nil, err
	}
	r.Redeploys = []RedeployOutcome{}
	if err := decodeJSON(redeploys, &r.Redeploys); err != nil {
		return nil, err
	}
	return &r, nil
}

// CreateRun queues a run of d.
func (s *Store) CreateRun(ctx context.Context, d *storedDefinition, trigger, startedBy string) (*Run, error) {
	id, ts := xid.New().String(), now()
	if _, err := s.db.ExecContext(ctx, `INSERT INTO build_runs (id, definition_id, environment_id, status, trigger_kind,
		git_ref, started_by, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, d.ID, d.BuilderEnvironmentID, StatusQueued, trigger, d.Ref, startedBy, ts, ts); err != nil {
		return nil, fmt.Errorf("queueing build run: %w", err)
	}
	return s.Run(ctx, id)
}

// Run loads one run without its log.
func (s *Store) Run(ctx context.Context, id string) (*Run, error) {
	r, err := scanRun(s.db.QueryRowContext(ctx, `SELECT `+runColumns+` FROM build_runs r
		LEFT JOIN build_definitions d ON d.id = r.definition_id WHERE r.id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("loading build run: %w", err)
	}
	return r, nil
}

// ListRuns pages the history of one definition, newest first.
func (s *Store) ListRuns(ctx context.Context, definitionID string, page, perPage int) ([]Run, int64, error) {
	var total int64
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM build_runs WHERE definition_id = ?`, definitionID).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("counting build runs: %w", err)
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+runColumns+` FROM build_runs r
		LEFT JOIN build_definitions d ON d.id = r.definition_id
		WHERE r.definition_id = ? ORDER BY r.created_at DESC, r.id DESC LIMIT ? OFFSET ?`,
		definitionID, perPage, (page-1)*perPage)
	if err != nil {
		return nil, 0, fmt.Errorf("listing build runs: %w", err)
	}
	defer func() { closeutil.Report(rows.Close(), "rows") }()
	out := []Run{}
	for rows.Next() {
		r, err := scanRun(rows)
		if err != nil {
			return nil, 0, fmt.Errorf("reading build run: %w", err)
		}
		out = append(out, *r)
	}
	return out, total, rows.Err()
}

// RunLog returns the stored log of id from offset.
func (s *Store) RunLog(ctx context.Context, id string, offset int) (*RunLog, error) {
	var text, status string
	err := s.db.QueryRowContext(ctx, `SELECT log, status FROM build_runs WHERE id = ?`, id).Scan(&text, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("reading build log: %w", err)
	}
	if offset < 0 || offset > len(text) {
		offset = 0
	}
	return &RunLog{RunID: id, Status: status, Offset: offset, Next: len(text), Text: text[offset:], Done: finished(status)}, nil
}

func finished(status string) bool {
	return status == StatusSucceeded || status == StatusFailed || status == StatusCancelled
}

// markRunning moves a queued run to running.
func (s *Store) markRunning(ctx context.Context, id string) error {
	ts := now()
	if _, err := s.db.ExecContext(ctx, `UPDATE build_runs SET status = ?, started_at = ?, updated_at = ? WHERE id = ?`,
		StatusRunning, ts, ts, id); err != nil {
		return fmt.Errorf("marking build running: %w", err)
	}
	return nil
}

// saveProgress writes the log and commit so far and reports whether a cancel
// was requested, which is how a cancel reaches a run on another HA node.
func (s *Store) saveProgress(ctx context.Context, id, log, commit string) (bool, error) {
	if _, err := s.db.ExecContext(ctx, `UPDATE build_runs SET log = ?, commit_sha = ?, updated_at = ? WHERE id = ?`,
		capLog(log), commit, now(), id); err != nil {
		return false, fmt.Errorf("saving build progress: %w", err)
	}
	var cancel int
	if err := s.db.QueryRowContext(ctx, `SELECT cancel_requested FROM build_runs WHERE id = ?`, id).Scan(&cancel); err != nil {
		return false, fmt.Errorf("reading cancel flag: %w", err)
	}
	return cancel == 1, nil
}

// finishRun records a run's outcome and the definition's last status.
func (s *Store) finishRun(ctx context.Context, run *Run, status, log, errMsg string) error {
	refs, err := encodeJSON(run.ImageRefs)
	if err != nil {
		return err
	}
	redeploys, err := encodeJSON(append([]RedeployOutcome{}, run.Redeploys...))
	if err != nil {
		return err
	}
	ts := now()
	return withTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE build_runs SET status = ?, log = ?, error = ?, commit_sha = ?, image_refs = ?,
			image_digest = ?, sbom_id = ?, sbom_error = ?, spdx_sbom_id = ?, spdx_sbom_error = ?, redeploy_report = ?, finished_at = ?, updated_at = ? WHERE id = ?`,
			status, capLog(log), errMsg, run.CommitSHA, refs, run.ImageDigest, run.SBOMID, run.SBOMError, run.SPDXSBOMID, run.SPDXSBOMError, redeploys, ts, ts, run.ID); err != nil {
			return fmt.Errorf("finishing build run: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE build_definitions SET last_run_at = ?, last_status = ?, updated_at = ? WHERE id = ?`,
			ts, status, ts, run.DefinitionID); err != nil {
			return fmt.Errorf("recording last build status: %w", err)
		}
		return nil
	})
}

// requestCancel flags an active run; false when the run is already finished.
func (s *Store) requestCancel(ctx context.Context, id string) (bool, error) {
	res, err := s.db.ExecContext(ctx, `UPDATE build_runs SET cancel_requested = 1, updated_at = ?
		WHERE id = ? AND status IN ('queued', 'running')`, now(), id)
	if err != nil {
		return false, fmt.Errorf("requesting build cancel: %w", err)
	}
	return coredb.RowsAffected(res) > 0, nil
}

// failStale closes runs whose node stopped writing progress, so a crash never
// leaves a definition showing "running" forever.
func (s *Store) failStale(ctx context.Context, olderThan time.Duration) (int64, error) {
	cutoff := time.Now().UTC().Add(-olderThan).Format(time.RFC3339)
	ts := now()
	res, err := s.db.ExecContext(ctx, `UPDATE build_runs SET status = ?, error = ?, finished_at = ?, updated_at = ?
		WHERE status IN ('queued', 'running') AND updated_at < ?`,
		StatusFailed, "the build was interrupted: the server running it stopped", ts, ts, cutoff)
	if err != nil {
		return 0, fmt.Errorf("closing interrupted builds: %w", err)
	}
	return coredb.RowsAffected(res), nil
}

// capLog keeps the last maxLogBytes of a log, cut at a line boundary.
func capLog(log string) string {
	if len(log) <= maxLogBytes {
		return log
	}
	tail := log[len(log)-maxLogBytes:]
	if i := strings.IndexByte(tail, '\n'); i >= 0 {
		tail = tail[i+1:]
	}
	return "[earlier output truncated]\n" + tail
}

// withTx runs fn in a transaction, rolling back on any error.
func withTx(ctx context.Context, db *sql.DB, fn func(tx *sql.Tx) error) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("starting transaction: %w", err)
	}
	if err := fn(tx); err != nil {
		closeutil.Rollback(tx)
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("committing transaction: %w", err)
	}
	return nil
}

// userActive reports whether id names an active user; a deleted user reads as inactive, so
// an unattended run has nobody to act as.
func (s *Store) userActive(ctx context.Context, id string) (bool, error) {
	var active int
	err := s.db.QueryRowContext(ctx, `SELECT is_active FROM users WHERE id = ?`, id).Scan(&active)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("reading user %s: %w", id, err)
	}
	return active != 0, nil
}
