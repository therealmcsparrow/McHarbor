// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package unseal

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/rs/xid"

	"github.com/therealmcsparrow/mcharbor/core/db"
)

// Mode is how the seal is opened by a person.
type Mode string

// ModePassphrase opens the seal with one passphrase.
const ModePassphrase Mode = "passphrase"

// ModeShamir opens the seal with a quorum of shares (milestone 4).
const ModeShamir Mode = "shamir"

// PeerHandover values: automatic hands the key to a restarted peer; pairing needs the peer's code.
const (
	PeerHandoverAutomatic = "automatic"
	PeerHandoverPairing   = "pairing"
)

// ResetWithoutPassphrase values: allowed lets an admin reissue credentials on an unsealed node
// without the old passphrase; disallowed always asks for a credential.
const (
	ResetAllowed    = "allowed"
	ResetDisallowed = "disallowed"
)

// Config is the single seal_config row; a missing row is a seal that was never turned on.
type Config struct {
	State       ConfigState
	Mode        Mode
	SealID      string
	MasterCheck string
	// ShareThreshold of ShareCount shares open a ModeShamir seal; ShareVerifiers[i] checks share i+1.
	ShareThreshold         int
	ShareCount             int
	ShareVerifiers         []string
	SealGeneration         int64
	FailedAttempts         int
	LockedUntil            time.Time
	PeerHandover           string
	ResetWithoutPassphrase string
	// Revision counts the writes of the row; SaveConfigTx writes only over the revision it was read at.
	Revision int64
}

// ErrSealChanged means another node changed the seal between reading and writing it; nothing was written.
var ErrSealChanged = errors.New("unseal: the seal was changed on another node at the same time")

// DefaultConfig is the state of an install that never turned the seal on.
func DefaultConfig() Config {
	return Config{State: ConfigDisabled, PeerHandover: PeerHandoverAutomatic, ResetWithoutPassphrase: ResetAllowed}
}

// Enabled reports whether the seal is on.
func (c Config) Enabled() bool { return c.State == ConfigEnabled }

// On reports whether the vault seal protects the master key of the install in database; an install that
// cannot be read counts as not sealed, which is the cautious answer for every check that asks.
func On(ctx context.Context, database *sql.DB) bool {
	if database == nil {
		return false
	}
	cfg, err := NewStore(database).Config(ctx)
	return err == nil && cfg.Enabled()
}

// StoredEnvelope is one seal_envelopes row: the envelope plus when it was made and last opened.
type StoredEnvelope struct {
	Envelope
	Label      string
	CreatedAt  string
	LastUsedAt string
}

// Store reads and writes the seal tables; it never sees a plaintext master or credential.
type Store struct {
	db  *sql.DB
	now func() time.Time
}

// NewStore returns a Store over database.
func NewStore(database *sql.DB) *Store {
	return &Store{db: database, now: time.Now}
}

func (s *Store) stamp() string { return s.now().UTC().Format(time.RFC3339Nano) }

func parseStamp(v string) time.Time {
	if v == "" {
		return time.Time{}
	}
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02 15:04:05.999999999-07:00", "2006-01-02 15:04:05"} {
		if t, err := time.Parse(layout, v); err == nil {
			return t.UTC()
		}
	}
	return time.Time{}
}

// Tx runs fn in one transaction.
func (s *Store) Tx(ctx context.Context, fn func(tx *sql.Tx) error) error {
	return db.TxContext(ctx, s.db, fn)
}

type queryer interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// Config reads the seal_config row, or DefaultConfig when there is none.
func (s *Store) Config(ctx context.Context) (Config, error) {
	return s.config(ctx, s.db)
}

// ConfigTx reads the seal_config row inside tx.
func (s *Store) ConfigTx(ctx context.Context, tx *sql.Tx) (Config, error) {
	return s.config(ctx, tx)
}

func (s *Store) config(ctx context.Context, q queryer) (Config, error) {
	c := DefaultConfig()
	var state, mode, locked, verifiers string
	err := q.QueryRowContext(ctx, `SELECT state, mode, seal_id, master_check, share_threshold, share_count, share_verifiers, seal_generation, failed_attempts,
		locked_until, peer_handover, reset_without_passphrase, revision FROM seal_config WHERE id = ?`, ConfigRowID).
		Scan(&state, &mode, &c.SealID, &c.MasterCheck, &c.ShareThreshold, &c.ShareCount, &verifiers, &c.SealGeneration, &c.FailedAttempts, &locked,
			&c.PeerHandover, &c.ResetWithoutPassphrase, &c.Revision)
	if errors.Is(err, sql.ErrNoRows) {
		return DefaultConfig(), nil
	}
	if err != nil {
		return Config{}, fmt.Errorf("reading seal config: %w", err)
	}
	c.State, c.Mode, c.LockedUntil = ConfigState(state), Mode(mode), parseStamp(locked)
	if verifiers != "" {
		c.ShareVerifiers = strings.Split(verifiers, ",")
	}
	return c, nil
}

// SaveConfigTx writes c inside tx if the row is still the one c was read from, and ErrSealChanged
// otherwise: nodes lock only within themselves, and an old record written over a new seal would leave
// envelopes nothing can open. The failure count is kept unless c clears it, since other nodes add to it.
func (s *Store) SaveConfigTx(ctx context.Context, tx *sql.Tx, c *Config) error {
	now, locked := s.stamp(), ""
	if !c.LockedUntil.IsZero() {
		locked = c.LockedUntil.UTC().Format(time.RFC3339Nano)
	}
	verifiers := strings.Join(c.ShareVerifiers, ",")
	res, err := tx.ExecContext(ctx, `UPDATE seal_config SET state = ?, mode = ?, seal_id = ?, master_check = ?, share_threshold = ?, share_count = ?,
		share_verifiers = ?, seal_generation = ?, failed_attempts = CASE WHEN ? = 0 THEN 0 ELSE failed_attempts END,
		locked_until = CASE WHEN ? = 0 THEN '' ELSE locked_until END, peer_handover = ?, reset_without_passphrase = ?, revision = revision + 1, updated_at = ?
		WHERE id = ? AND revision = ?`,
		string(c.State), string(c.Mode), c.SealID, c.MasterCheck, c.ShareThreshold, c.ShareCount, verifiers, c.SealGeneration,
		c.FailedAttempts, c.FailedAttempts, c.PeerHandover, c.ResetWithoutPassphrase, now, ConfigRowID, c.Revision)
	if err != nil {
		return fmt.Errorf("writing seal config: %w", err)
	}
	if db.RowsAffected(res) > 0 {
		c.Revision++
		return nil
	}
	var rows int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM seal_config WHERE id = ?`, ConfigRowID).Scan(&rows); err != nil {
		return fmt.Errorf("writing seal config: %w", err)
	}
	if rows > 0 || c.Revision > 0 {
		return ErrSealChanged
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO seal_config (id, state, mode, seal_id, master_check, share_threshold, share_count, share_verifiers, seal_generation,
		failed_attempts, locked_until, peer_handover, reset_without_passphrase, revision, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?)`,
		ConfigRowID, string(c.State), string(c.Mode), c.SealID, c.MasterCheck, c.ShareThreshold, c.ShareCount, verifiers, c.SealGeneration,
		c.FailedAttempts, locked, c.PeerHandover, c.ResetWithoutPassphrase, now, now); err != nil {
		return fmt.Errorf("writing seal config: %w", err)
	}
	c.Revision = 1
	return nil
}

// InsertEnvelopeTx stores env inside tx; label and createdBy are display-only.
func (s *Store) InsertEnvelopeTx(ctx context.Context, tx *sql.Tx, env Envelope, label, createdBy string) error {
	now := s.stamp()
	_, err := tx.ExecContext(ctx, `INSERT INTO seal_envelopes (id, seal_id, kind, kdf, salt, wrapped, label, created_by,
		last_used_at, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, '', ?, ?)`,
		env.ID, env.SealID, string(env.Kind), env.KDF, env.Salt, env.Wrapped, label, createdBy, now, now)
	if err != nil {
		return fmt.Errorf("storing %s envelope: %w", env.Kind, err)
	}
	return nil
}

// DeleteEnvelopesTx removes envelopes inside tx: those of the given kinds under sealID, or every
// envelope when sealID is empty.
func (s *Store) DeleteEnvelopesTx(ctx context.Context, tx *sql.Tx, sealID string, kinds ...Kind) error {
	if sealID == "" {
		if _, err := tx.ExecContext(ctx, `DELETE FROM seal_envelopes`); err != nil {
			return fmt.Errorf("deleting seal envelopes: %w", err)
		}
		return nil
	}
	for _, k := range kinds {
		if _, err := tx.ExecContext(ctx, `DELETE FROM seal_envelopes WHERE seal_id = ? AND kind = ?`, sealID, string(k)); err != nil {
			return fmt.Errorf("deleting %s envelopes: %w", k, err)
		}
	}
	return nil
}

// Envelopes returns the envelopes of sealID, oldest first.
func (s *Store) Envelopes(ctx context.Context, sealID string) ([]StoredEnvelope, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, seal_id, kind, kdf, salt, wrapped, label, created_at, last_used_at
		FROM seal_envelopes WHERE seal_id = ? ORDER BY created_at, id LIMIT 1000`, sealID)
	if err != nil {
		return nil, fmt.Errorf("reading seal envelopes: %w", err)
	}
	defer func() { db.CloseRows(rows) }()
	var out []StoredEnvelope
	for rows.Next() {
		var e StoredEnvelope
		var kind string
		if err := rows.Scan(&e.ID, &e.SealID, &kind, &e.KDF, &e.Salt, &e.Wrapped, &e.Label, &e.CreatedAt, &e.LastUsedAt); err != nil {
			return nil, fmt.Errorf("scanning seal envelope: %w", err)
		}
		e.Kind = Kind(kind)
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading seal envelopes: %w", err)
	}
	return out, nil
}

// EnvelopeOfKind returns the newest envelope of kind under sealID, and whether there is one.
func (s *Store) EnvelopeOfKind(ctx context.Context, sealID string, kind Kind) (StoredEnvelope, bool, error) {
	all, err := s.Envelopes(ctx, sealID)
	if err != nil {
		return StoredEnvelope{}, false, err
	}
	for i := len(all) - 1; i >= 0; i-- {
		if all[i].Kind == kind {
			return all[i], true, nil
		}
	}
	return StoredEnvelope{}, false, nil
}

// TouchEnvelope records that envelope id just opened the seal.
func (s *Store) TouchEnvelope(ctx context.Context, id string) error {
	now := s.stamp()
	if _, err := s.db.ExecContext(ctx, `UPDATE seal_envelopes SET last_used_at = ?, updated_at = ? WHERE id = ?`, now, now, id); err != nil {
		return fmt.Errorf("touching seal envelope: %w", err)
	}
	return nil
}

// RecordFailure counts one failed credential cluster-wide and sets the lockout; it returns the
// updated row so the caller can say how long the lockout lasts.
func (s *Store) RecordFailure(ctx context.Context) (Config, error) {
	var out Config
	err := s.Tx(ctx, func(tx *sql.Tx) error {
		// The increment is one statement, so two nodes counting at once never lose an attempt.
		if _, err := tx.ExecContext(ctx, `UPDATE seal_config SET failed_attempts = failed_attempts + 1, updated_at = ? WHERE id = ?`,
			s.stamp(), ConfigRowID); err != nil {
			return fmt.Errorf("counting a seal failure: %w", err)
		}
		c, err := s.ConfigTx(ctx, tx)
		if err != nil {
			return err
		}
		if d := LockoutDelay(c.FailedAttempts); d > 0 {
			c.LockedUntil = s.now().UTC().Add(d)
			if _, err := tx.ExecContext(ctx, `UPDATE seal_config SET locked_until = ?, updated_at = ? WHERE id = ?`,
				c.LockedUntil.Format(time.RFC3339Nano), s.stamp(), ConfigRowID); err != nil {
				return fmt.Errorf("setting the seal lockout: %w", err)
			}
		}
		out = c
		return nil
	})
	return out, err
}

// EnvelopeOfAnySeal returns the newest envelope of kind whatever seal id it carries; the
// previous-master envelope outlives the seal id a disable clears.
func (s *Store) EnvelopeOfAnySeal(ctx context.Context, kind Kind) (StoredEnvelope, bool, error) {
	var e StoredEnvelope
	var k string
	err := s.db.QueryRowContext(ctx, `SELECT id, seal_id, kind, kdf, salt, wrapped, created_at, last_used_at
		FROM seal_envelopes WHERE kind = ? ORDER BY created_at DESC, id DESC LIMIT 1`, string(kind)).
		Scan(&e.ID, &e.SealID, &k, &e.KDF, &e.Salt, &e.Wrapped, &e.CreatedAt, &e.LastUsedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return StoredEnvelope{}, false, nil
	}
	if err != nil {
		return StoredEnvelope{}, false, fmt.Errorf("reading the %s envelope: %w", kind, err)
	}
	e.Kind = Kind(k)
	return e, true, nil
}

// DeleteEnvelopeByID removes one envelope.
func (s *Store) DeleteEnvelopeByID(ctx context.Context, id string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM seal_envelopes WHERE id = ?`, id); err != nil {
		return fmt.Errorf("deleting a seal envelope: %w", err)
	}
	return nil
}

// FinishDisableTx is the commit of turning the seal off: every envelope but the previous master's is
// deleted and the state becomes disabled. The previous master stays until nothing needs it.
func (s *Store) FinishDisableTx(ctx context.Context, tx *sql.Tx, c Config) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM seal_envelopes WHERE kind <> ?`, string(KindPreviousMaster)); err != nil {
		return fmt.Errorf("deleting seal envelopes: %w", err)
	}
	c.State, c.Mode, c.MasterCheck = ConfigDisabled, "", ""
	c.ShareThreshold, c.ShareCount, c.ShareVerifiers = 0, 0, nil
	c.FailedAttempts, c.LockedUntil = 0, time.Time{}
	c.SealGeneration++
	return s.SaveConfigTx(ctx, tx, &c)
}

// ResetFailures clears the counter after a credential opened the seal.
func (s *Store) ResetFailures(ctx context.Context) error {
	now := s.stamp()
	if _, err := s.db.ExecContext(ctx, `UPDATE seal_config SET failed_attempts = 0, locked_until = '', updated_at = ? WHERE id = ?`,
		now, ConfigRowID); err != nil {
		return fmt.Errorf("resetting seal failures: %w", err)
	}
	return nil
}

// UpsertNode mirrors one node's seal state, so the settings panel can list the nodes.
func (s *Store) UpsertNode(ctx context.Context, nodeID string, state State, method, reason string) error {
	if nodeID == "" {
		return nil
	}
	now := s.stamp()
	_, err := s.db.ExecContext(ctx, `INSERT INTO seal_node_state (id, state, method, reason, state_since, heartbeat_at, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET state = excluded.state, method = excluded.method, reason = excluded.reason,
		state_since = excluded.state_since, heartbeat_at = excluded.heartbeat_at, updated_at = excluded.updated_at`,
		nodeID, string(state), method, reason, now, now, now, now)
	if err != nil {
		return fmt.Errorf("recording node seal state: %w", err)
	}
	return nil
}

// NewID returns a fresh id for a seal or an envelope.
func NewID() string { return xid.New().String() }

// LockoutDelay is how long the next attempt waits after failures consecutive failures: nothing up to
// nine, then 2^(n−10) minutes from the tenth, capped at an hour. It never locks out for good.
func LockoutDelay(failures int) time.Duration {
	if failures < 10 {
		return 0
	}
	if failures-10 >= 6 {
		return time.Hour
	}
	return time.Duration(1<<(failures-10)) * time.Minute
}
