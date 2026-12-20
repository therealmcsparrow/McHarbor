// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package importer

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/rs/xid"

	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
)

// store is the data layer of import sessions. The compose file, the env text, override files and
// a registry password are staged encrypted, because they hold credentials.
type store struct {
	db  *sql.DB
	enc *encryption.Service
}

// storedItem is one import_items row with its secret columns decrypted.
type storedItem struct {
	Item
	OriginalName string
	ComposeText  string
	EnvText      string
	Overrides    []NamedFile
	Secret       string
	Notes        []Finding
	// sourceEnv is the session's source environment, filled by the service, never stored here.
	sourceEnv string
	// resultGitRepo is the repository an apply created for the GitOps choice, kept for the audit.
	resultGitRepo string
}

func nowUTC() string { return time.Now().UTC().Format(time.RFC3339) }

func toJSON(v any) (string, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return "", fmt.Errorf("encoding import column: %w", err)
	}
	return string(b), nil
}

func (s *store) seal(plain string) (string, error) {
	if plain == "" {
		return "", nil
	}
	out, err := s.enc.Encrypt(plain)
	if err != nil {
		return "", fmt.Errorf("encrypting staged import data: %w", err)
	}
	return out, nil
}

func (s *store) open(sealed string) (string, error) {
	if sealed == "" {
		return "", nil
	}
	out, err := s.enc.Decrypt(sealed)
	if err != nil {
		return "", fmt.Errorf("decrypting staged import data: %w", err)
	}
	return out, nil
}

// createSession writes a session and its items in one transaction.
func (s *store) createSession(ctx context.Context, sess Session, items []storedItem) (string, error) {
	sess.ID = xid.New().String()
	now := time.Now().UTC()
	sess.CreatedAt, sess.UpdatedAt = now.Format(time.RFC3339), now.Format(time.RFC3339)
	sess.ExpiresAt = now.Add(sessionLifetime).Format(time.RFC3339)
	warnings, err := toJSON(nonNilFindings(sess.Warnings))
	if err != nil {
		return "", err
	}
	endpoints, err := toJSON(sess.Endpoints)
	if err != nil {
		return "", err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", fmt.Errorf("starting import session: %w", err)
	}
	defer db.RollbackTx(tx)
	running := 0
	if sess.ToolRunning {
		running = 1
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO import_sessions (id, source_kind, source_label, source_environment_id, version, warnings,
		tool_running, endpoints, created_by, status, expires_at, created_at, updated_at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		sess.ID, sess.SourceKind, sess.SourceLabel, sess.SourceEnvironmentID, sess.Version, warnings, running, endpoints,
		sess.CreatedBy, StatusStaged, sess.ExpiresAt, sess.CreatedAt, sess.UpdatedAt); err != nil {
		return "", fmt.Errorf("inserting import session: %w", err)
	}
	for _, it := range items {
		if err := s.insertItem(ctx, tx, sess.ID, it, sess.CreatedAt); err != nil {
			return "", err
		}
	}
	if err := tx.Commit(); err != nil {
		return "", fmt.Errorf("committing import session: %w", err)
	}
	return sess.ID, nil
}

func (s *store) insertItem(ctx context.Context, tx *sql.Tx, sessionID string, it storedItem, now string) error {
	compose, err := s.seal(it.ComposeText)
	if err != nil {
		return err
	}
	env, err := s.seal(it.EnvText)
	if err != nil {
		return err
	}
	overridesJSON, err := toJSON(it.Overrides)
	if err != nil {
		return err
	}
	overrides := ""
	if len(it.Overrides) > 0 {
		if overrides, err = s.seal(overridesJSON); err != nil {
			return err
		}
	}
	secret, err := s.seal(it.Secret)
	if err != nil {
		return err
	}
	meta, err := toJSON(it.Meta)
	if err != nil {
		return err
	}
	notes, err := toJSON(nonNilFindings(it.Notes))
	if err != nil {
		return err
	}
	findings, err := toJSON(nonNilFindings(it.Findings))
	if err != nil {
		return err
	}
	choices, err := toJSON(it.Choices)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO import_items (id, session_id, kind, source_ref, original_name, name, portainer_endpoint,
		target_environment_id, compose_enc, env_enc, overrides_enc, secret_enc, meta, notes, findings, choices, decision, created_at, updated_at)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		xid.New().String(), sessionID, it.Kind, it.SourceRef, it.OriginalName, it.Name, it.PortainerEndpoint, it.TargetEnvironmentID,
		compose, env, overrides, secret, meta, notes, findings, choices, it.Decision, now, now); err != nil {
		return fmt.Errorf("inserting import item: %w", err)
	}
	return nil
}

func nonNilFindings(f []Finding) []Finding {
	if f == nil {
		return []Finding{}
	}
	return f
}

const sessionColumns = `id, source_kind, source_label, source_environment_id, version, warnings, tool_running, endpoints,
	created_by, status, expires_at, created_at, updated_at`

func scanSession(row interface{ Scan(...any) error }) (Session, error) {
	var s Session
	var warnings, endpoints string
	var running int
	if err := row.Scan(&s.ID, &s.SourceKind, &s.SourceLabel, &s.SourceEnvironmentID, &s.Version, &warnings, &running, &endpoints,
		&s.CreatedBy, &s.Status, &s.ExpiresAt, &s.CreatedAt, &s.UpdatedAt); err != nil {
		return s, err
	}
	s.ToolRunning = running == 1
	if err := json.Unmarshal([]byte(warnings), &s.Warnings); err != nil {
		return s, fmt.Errorf("decoding session warnings: %w", err)
	}
	if err := json.Unmarshal([]byte(endpoints), &s.Endpoints); err != nil {
		return s, fmt.Errorf("decoding session endpoints: %w", err)
	}
	if s.Endpoints == nil {
		s.Endpoints = []Endpoint{}
	}
	return s, nil
}

// listSessions returns the newest sessions first with their item counts.
func (s *store) listSessions(ctx context.Context) ([]Session, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+sessionColumns+`, (SELECT COUNT(*) FROM import_items i WHERE i.session_id = import_sessions.id)
		FROM import_sessions ORDER BY created_at DESC LIMIT 1000`)
	if err != nil {
		return nil, fmt.Errorf("listing import sessions: %w", err)
	}
	defer func() {
		if cerr := rows.Close(); cerr != nil {
			slog.Warn("closing import session rows failed", "error", cerr)
		}
	}()
	out := []Session{}
	for rows.Next() {
		var sess Session
		var warnings, endpoints string
		var running int
		if err := rows.Scan(&sess.ID, &sess.SourceKind, &sess.SourceLabel, &sess.SourceEnvironmentID, &sess.Version, &warnings, &running, &endpoints,
			&sess.CreatedBy, &sess.Status, &sess.ExpiresAt, &sess.CreatedAt, &sess.UpdatedAt, &sess.ItemCount); err != nil {
			return nil, fmt.Errorf("reading import session: %w", err)
		}
		sess.ToolRunning = running == 1
		if err := json.Unmarshal([]byte(warnings), &sess.Warnings); err != nil {
			return nil, fmt.Errorf("decoding session warnings: %w", err)
		}
		if err := json.Unmarshal([]byte(endpoints), &sess.Endpoints); err != nil {
			return nil, fmt.Errorf("decoding session endpoints: %w", err)
		}
		out = append(out, sess)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("listing import sessions: %w", err)
	}
	return out, nil
}

// session returns one session, or ErrSessionNotFound.
func (s *store) session(ctx context.Context, id string) (Session, error) {
	sess, err := scanSession(s.db.QueryRowContext(ctx, `SELECT `+sessionColumns+` FROM import_sessions WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return sess, ErrSessionNotFound
	}
	if err != nil {
		return sess, fmt.Errorf("reading import session: %w", err)
	}
	return sess, nil
}

const itemColumns = `id, session_id, kind, source_ref, original_name, name, portainer_endpoint, target_environment_id, compose_enc, env_enc,
	overrides_enc, secret_enc, meta, notes, findings, choices, decision, result_stack_id, result_secrets, last_error, last_error_detail,
	created_at, updated_at`

func (s *store) scanItem(row interface{ Scan(...any) error }) (storedItem, error) {
	var it storedItem
	var compose, env, overrides, secret, meta, notes, findings, choices, secrets string
	if err := row.Scan(&it.ID, &it.SessionID, &it.Kind, &it.SourceRef, &it.OriginalName, &it.Name, &it.PortainerEndpoint, &it.TargetEnvironmentID,
		&compose, &env, &overrides, &secret, &meta, &notes, &findings, &choices, &it.Decision, &it.ResultStack, &secrets,
		&it.LastError, &it.LastErrorDetail, &it.CreatedAt, &it.UpdatedAt); err != nil {
		return it, err
	}
	var err error
	if it.ComposeText, err = s.open(compose); err != nil {
		return it, err
	}
	if it.EnvText, err = s.open(env); err != nil {
		return it, err
	}
	if it.Secret, err = s.open(secret); err != nil {
		return it, err
	}
	if overrides != "" {
		plain, err := s.open(overrides)
		if err != nil {
			return it, err
		}
		if err := json.Unmarshal([]byte(plain), &it.Overrides); err != nil {
			return it, fmt.Errorf("decoding override files: %w", err)
		}
	}
	for _, pair := range []struct {
		raw string
		out any
	}{{meta, &it.Meta}, {notes, &it.Notes}, {findings, &it.Findings}, {choices, &it.Choices}, {secrets, &it.ResultSecrets}} {
		if err := json.Unmarshal([]byte(pair.raw), pair.out); err != nil {
			return it, fmt.Errorf("decoding import item column: %w", err)
		}
	}
	return it, nil
}

// items returns every item of a session in the order it was staged.
func (s *store) items(ctx context.Context, sessionID string) ([]storedItem, error) {
	// No LIMIT: bounded by maxStacks plus the registries one source can hold.
	rows, err := s.db.QueryContext(ctx, `SELECT `+itemColumns+` FROM import_items WHERE session_id = ? ORDER BY kind DESC, name ASC LIMIT 5000`, sessionID)
	if err != nil {
		return nil, fmt.Errorf("listing import items: %w", err)
	}
	defer func() {
		if cerr := rows.Close(); cerr != nil {
			slog.Warn("closing import item rows failed", "error", cerr)
		}
	}()
	var out []storedItem
	for rows.Next() {
		it, err := s.scanItem(rows) //nolint:contextcheck // decrypting a staged column is CPU-bound and takes no context
		if err != nil {
			return nil, fmt.Errorf("reading import item: %w", err)
		}
		out = append(out, it)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("listing import items: %w", err)
	}
	return out, nil
}

// item returns one item of a session, or ErrItemNotFound.
func (s *store) item(ctx context.Context, sessionID, itemID string) (storedItem, error) {
	it, err := s.scanItem(s.db.QueryRowContext(ctx, `SELECT `+itemColumns+` FROM import_items WHERE id = ? AND session_id = ?`, itemID, sessionID)) //nolint:contextcheck // decrypting a staged column is CPU-bound and takes no context
	if errors.Is(err, sql.ErrNoRows) {
		return it, ErrItemNotFound
	}
	if err != nil {
		return it, fmt.Errorf("reading import item: %w", err)
	}
	return it, nil
}

// saveReview writes an item's review fields and touches its session.
func (s *store) saveReview(ctx context.Context, it storedItem) error {
	findings, err := toJSON(nonNilFindings(it.Findings))
	if err != nil {
		return err
	}
	choices, err := toJSON(it.Choices)
	if err != nil {
		return err
	}
	meta, err := toJSON(it.Meta)
	if err != nil {
		return err
	}
	secret, err := s.seal(it.Secret)
	if err != nil {
		return err
	}
	now := nowUTC()
	res, err := s.db.ExecContext(ctx, `UPDATE import_items SET name = ?, target_environment_id = ?, findings = ?, choices = ?, meta = ?,
		secret_enc = ?, decision = ?, updated_at = ? WHERE id = ? AND session_id = ?`,
		it.Name, it.TargetEnvironmentID, findings, choices, meta, secret, it.Decision, now, it.ID, it.SessionID)
	if err != nil {
		return fmt.Errorf("saving import review: %w", err)
	}
	if db.RowsAffected(res) == 0 {
		return ErrItemNotFound
	}
	return s.touch(ctx, it.SessionID, now)
}

func (s *store) touch(ctx context.Context, sessionID, now string) error {
	if _, err := s.db.ExecContext(ctx, `UPDATE import_sessions SET updated_at = ?, expires_at = ? WHERE id = ?`,
		now, time.Now().UTC().Add(sessionLifetime).Format(time.RFC3339), sessionID); err != nil {
		return fmt.Errorf("touching import session: %w", err)
	}
	return nil
}

// recordResult stores an apply outcome and, on success, drops the staged files and the password,
// which are no longer needed once they live in the stack and the vault.
func (s *store) recordResult(ctx context.Context, it storedItem, ok bool, code, detail string) error {
	secrets, err := toJSON(it.ResultSecrets)
	if err != nil {
		return err
	}
	now := nowUTC()
	if ok {
		_, err = s.db.ExecContext(ctx, `UPDATE import_items SET decision = ?, result_stack_id = ?, result_secrets = ?, last_error = '',
			last_error_detail = '', compose_enc = '', env_enc = '', overrides_enc = '', secret_enc = '', updated_at = ? WHERE id = ?`,
			DecisionApplied, it.ResultStack, secrets, now, it.ID)
	} else {
		_, err = s.db.ExecContext(ctx, `UPDATE import_items SET last_error = ?, last_error_detail = ?, updated_at = ? WHERE id = ?`,
			code, detail, now, it.ID)
	}
	if err != nil {
		return fmt.Errorf("recording import result: %w", err)
	}
	return s.touch(ctx, it.SessionID, now)
}

// setStatus moves a session to a final state and purges every staged credential of it.
func (s *store) setStatus(ctx context.Context, id, status string) error {
	now := nowUTC()
	if _, err := s.db.ExecContext(ctx, `UPDATE import_sessions SET status = ?, updated_at = ? WHERE id = ?`, status, now, id); err != nil {
		return fmt.Errorf("closing import session: %w", err)
	}
	if status == StatusDiscarded || status == StatusExpired {
		if _, err := s.db.ExecContext(ctx, `UPDATE import_items SET compose_enc = '', env_enc = '', overrides_enc = '', secret_enc = '', updated_at = ? WHERE session_id = ?`, now, id); err != nil {
			return fmt.Errorf("purging staged import data: %w", err)
		}
	}
	return nil
}

// deleteSession removes a session and its items.
func (s *store) deleteSession(ctx context.Context, id string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM import_items WHERE session_id = ?`, id); err != nil {
		return fmt.Errorf("deleting import items: %w", err)
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM import_sessions WHERE id = ?`, id); err != nil {
		return fmt.Errorf("deleting import session: %w", err)
	}
	return nil
}

// purgeOlderThan deletes every session whose last update is older than cutoff, staged or not.
func (s *store) purgeOlderThan(ctx context.Context, cutoff time.Time) (int, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id FROM import_sessions WHERE updated_at < ? LIMIT 1000`, cutoff.UTC().Format(time.RFC3339))
	if err != nil {
		return 0, fmt.Errorf("finding stale import sessions: %w", err)
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			db.CloseRows(rows)
			return 0, fmt.Errorf("reading stale import session: %w", err)
		}
		ids = append(ids, id)
	}
	rerr := rows.Err()
	db.CloseRows(rows)
	if rerr != nil {
		return 0, fmt.Errorf("finding stale import sessions: %w", rerr)
	}
	for _, id := range ids {
		if err := s.deleteSession(ctx, id); err != nil {
			return 0, err
		}
	}
	return len(ids), nil
}
