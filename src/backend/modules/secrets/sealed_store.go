// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/rs/xid"

	"github.com/therealmcsparrow/mcharbor/core/contracts/sealedsecrets"
	"github.com/therealmcsparrow/mcharbor/core/docker"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
)

// ErrSealedModeUnknown is returned when a storage mode is neither plain nor tpm.
var ErrSealedModeUnknown = errors.New("unknown sealed storage mode")

// sealedStore is the module's one reader and writer of secret_backup_keys and sealed_storage_envs.
type sealedStore struct {
	db  *sql.DB
	enc *encryption.Service
}

func newSealedStore(db *sql.DB, enc *encryption.Service) *sealedStore {
	return &sealedStore{db: db, enc: enc}
}

// SetBackupKey stores passphrase under keyID encrypted at rest and makes it the active key;
// earlier keys stay so a backup made under them still restores.
func (s *sealedStore) SetBackupKey(ctx context.Context, keyID string, passphrase []byte, createdBy string) error {
	if keyID == "" || len(passphrase) == 0 {
		return fmt.Errorf("sealed backup key needs an id and a passphrase")
	}
	enc, err := s.enc.Encrypt(string(passphrase))
	if err != nil {
		return fmt.Errorf("encrypting sealed backup passphrase: %w", err)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("starting backup key change: %w", err)
	}
	defer func() { _ = tx.Rollback() }() //nolint:errcheck // the rollback after a commit has nothing to undo
	if dup, err := backupKeyExists(ctx, tx, keyID); err != nil {
		return err
	} else if dup {
		return ErrBackupKeyDuplicate
	}
	if _, err := tx.ExecContext(ctx, `UPDATE secret_backup_keys SET active = 0 WHERE active = 1`); err != nil {
		return fmt.Errorf("deactivating earlier backup keys: %w", err)
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO secret_backup_keys (id, key_id, passphrase_enc, created_by, created_at, active) VALUES (?, ?, ?, ?, ?, 1)`,
		xid.New().String(), keyID, enc, createdBy, time.Now().UTC().Format(time.RFC3339)); err != nil {
		return fmt.Errorf("storing sealed backup key: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("committing backup key change: %w", err)
	}
	return nil
}

// ActiveBackupKey returns the key new sealed backups are made under, or ErrNoBackupKey.
func (s *sealedStore) ActiveBackupKey(ctx context.Context) (string, []byte, error) {
	return s.backupKey(ctx, `SELECT key_id, passphrase_enc FROM secret_backup_keys WHERE active = 1`)
}

// PassphraseFor returns the stored passphrase of keyID, or ErrNoBackupKey.
func (s *sealedStore) PassphraseFor(ctx context.Context, keyID string) ([]byte, error) {
	_, pass, err := s.backupKey(ctx, `SELECT key_id, passphrase_enc FROM secret_backup_keys WHERE key_id = ?`, keyID)
	return pass, err
}

func (s *sealedStore) backupKey(ctx context.Context, query string, args ...any) (string, []byte, error) {
	var keyID, enc string
	err := s.db.QueryRowContext(ctx, query, args...).Scan(&keyID, &enc)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil, sealedsecrets.ErrNoBackupKey
	}
	if err != nil {
		return "", nil, fmt.Errorf("reading sealed backup key: %w", err)
	}
	plain, err := s.enc.Decrypt(enc)
	if err != nil {
		return "", nil, fmt.Errorf("decrypting sealed backup passphrase: %w", err)
	}
	return keyID, []byte(plain), nil
}

// AtRest returns where envID's sealed volumes live; plain when the environment has no row.
func (s *sealedStore) AtRest(ctx context.Context, envID string) (sealedsecrets.AtRest, error) {
	var out sealedsecrets.AtRest
	err := s.db.QueryRowContext(ctx, `SELECT mode, root FROM sealed_storage_envs WHERE env_id = ?`, envID).Scan(&out.Mode, &out.Root)
	if errors.Is(err, sql.ErrNoRows) {
		return sealedsecrets.AtRest{Mode: docker.AtRestPlain}, nil
	}
	if err != nil {
		return sealedsecrets.AtRest{}, fmt.Errorf("reading sealed storage of %s: %w", envID, err)
	}
	return out, nil
}

// SetAtRest records envID's sealed storage choice, replacing an earlier one.
func (s *sealedStore) SetAtRest(ctx context.Context, envID string, at sealedsecrets.AtRest, updatedBy string) error {
	if at.Mode != docker.AtRestPlain && at.Mode != docker.AtRestTPM {
		return ErrSealedModeUnknown
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO sealed_storage_envs (env_id, mode, root, updated_by, updated_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (env_id) DO UPDATE SET mode = excluded.mode, root = excluded.root,
			updated_by = excluded.updated_by, updated_at = excluded.updated_at`,
		envID, at.Mode, at.Root, updatedBy, time.Now().UTC().Format(time.RFC3339))
	if err != nil {
		return fmt.Errorf("storing sealed storage of %s: %w", envID, err)
	}
	return nil
}

// ErrBackupKeyDuplicate is returned when a backup key id is already stored; ids are stamped
// into archives, so one id must never name two passphrases.
var ErrBackupKeyDuplicate = errors.New("sealed backup key id already exists")

// BackupKeyStatus is what the API shows of the backup key: who set which id when, never the passphrase.
type BackupKeyStatus struct {
	Configured   bool   `json:"configured"`
	KeyID        string `json:"keyId,omitempty"`
	SetBy        string `json:"setBy,omitempty"`
	SetAt        string `json:"setAt,omitempty"`
	PreviousKeys int    `json:"previousKeys"`
}

// BackupKeyStatus reports the active key's id, setter and time and how many older keys still
// restore; it never reads the passphrase column.
func (s *sealedStore) BackupKeyStatus(ctx context.Context) (BackupKeyStatus, error) {
	var out BackupKeyStatus
	err := s.db.QueryRowContext(ctx, `
		SELECT k.key_id, COALESCE(u.username, k.created_by), k.created_at
		FROM secret_backup_keys k LEFT JOIN users u ON u.id = k.created_by
		WHERE k.active = 1`).Scan(&out.KeyID, &out.SetBy, &out.SetAt)
	switch {
	case errors.Is(err, sql.ErrNoRows):
	case err != nil:
		return BackupKeyStatus{}, fmt.Errorf("reading sealed backup key status: %w", err)
	default:
		out.Configured = true
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM secret_backup_keys WHERE active = 0`).Scan(&out.PreviousKeys); err != nil {
		return BackupKeyStatus{}, fmt.Errorf("counting earlier sealed backup keys: %w", err)
	}
	return out, nil
}

// backupKeyExists reports whether keyID is already stored, inside tx so the check and the insert agree.
func backupKeyExists(ctx context.Context, tx *sql.Tx, keyID string) (bool, error) {
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM secret_backup_keys WHERE key_id = ?`, keyID).Scan(&n); err != nil {
		return false, fmt.Errorf("checking sealed backup key id: %w", err)
	}
	return n > 0, nil
}

// RecentViews counts userID's sealed views since since, the same audit-row count the vault
// reveal limits on.
func (s *sealedStore) RecentViews(ctx context.Context, userID string, since time.Time) (int, error) {
	var n int
	if err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM audit_logs WHERE user_id = ? AND action = ? AND timestamp >= ?`,
		userID, auditSealedView, since.UTC().Format(time.RFC3339)).Scan(&n); err != nil {
		return 0, fmt.Errorf("counting recent sealed views: %w", err)
	}
	return n, nil
}

// SealedStorageRecord is an environment's stored sealed storage row. VerifiedState is the
// monitor's outage signal (ok or unavailable); Verification is the separate setup check.
type SealedStorageRecord struct {
	Mode          string
	Root          string
	VerifiedState string
	VerifiedAt    string
	Verification  SealedVerification
}

// StorageRecord returns envID's stored row, plain and unverified when there is none.
func (s *sealedStore) StorageRecord(ctx context.Context, envID string) (SealedStorageRecord, error) {
	var out SealedStorageRecord
	var checks string
	v := &out.Verification
	err := s.db.QueryRowContext(ctx, `
		SELECT mode, root, verified_state, verified_at, verification, verification_by, verification_root, verification_at, verification_checks
		FROM sealed_storage_envs WHERE env_id = ?`, envID).
		Scan(&out.Mode, &out.Root, &out.VerifiedState, &out.VerifiedAt, &v.State, &v.By, &v.Root, &v.At, &checks)
	if errors.Is(err, sql.ErrNoRows) {
		return SealedStorageRecord{Mode: docker.AtRestPlain}, nil
	}
	if err != nil {
		return SealedStorageRecord{}, fmt.Errorf("reading sealed storage of %s: %w", envID, err)
	}
	if checks != "" {
		v.Checks = &SealedChecks{}
		if err := json.Unmarshal([]byte(checks), v.Checks); err != nil {
			return SealedStorageRecord{}, fmt.Errorf("reading the verification checks of %s: %w", envID, err)
		}
	}
	return out, nil
}

// ChangeAtRest stores envID's new storage choice and marks each named sealed volume for
// rematerialisation in one transaction, so a mode never changes without its volumes following.
// The verified state is cleared: it described the old root.
func (s *sealedStore) ChangeAtRest(ctx context.Context, envID string, at sealedsecrets.AtRest, updatedBy string, volumes []string) error {
	if at.Mode != docker.AtRestPlain && at.Mode != docker.AtRestTPM {
		return ErrSealedModeUnknown
	}
	now := time.Now().UTC().Format(time.RFC3339)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("starting sealed storage change: %w", err)
	}
	defer func() { _ = tx.Rollback() }() //nolint:errcheck // the rollback after a commit has nothing to undo
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO sealed_storage_envs (env_id, mode, root, verified_state, verified_at, updated_by, updated_at) VALUES (?, ?, ?, '', '', ?, ?)
		ON CONFLICT (env_id) DO UPDATE SET mode = excluded.mode, root = excluded.root, verified_state = '', verified_at = '',
			updated_by = excluded.updated_by, updated_at = excluded.updated_at`,
		envID, at.Mode, at.Root, updatedBy, now); err != nil {
		return fmt.Errorf("storing sealed storage of %s: %w", envID, err)
	}
	for _, name := range volumes {
		if _, err := tx.ExecContext(ctx, `DELETE FROM sealed_rematerialise WHERE env_id = ? AND volume_name = ?`, envID, name); err != nil {
			return fmt.Errorf("clearing the rematerialise mark of %s: %w", name, err)
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO sealed_rematerialise (env_id, volume_name, mode, marked_at) VALUES (?, ?, ?, ?)`,
			envID, name, at.Mode, now); err != nil {
			return fmt.Errorf("marking %s for rematerialisation: %w", name, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("committing sealed storage change: %w", err)
	}
	return nil
}

// PendingRematerialise reports whether volume in envID was marked by a mode change and not yet
// rematerialised; a refresh in place must not write into the old storage.
func (s *sealedStore) PendingRematerialise(ctx context.Context, envID, volume string) (bool, error) {
	var n int
	if err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM sealed_rematerialise WHERE env_id = ? AND volume_name = ?`, envID, volume).Scan(&n); err != nil {
		return false, fmt.Errorf("reading the rematerialise mark of %s: %w", volume, err)
	}
	return n > 0, nil
}

// ClearRematerialise drops volume's mark once a deploy has rematerialised it.
func (s *sealedStore) ClearRematerialise(ctx context.Context, envID, volume string) error {
	if _, err := s.db.ExecContext(ctx,
		`DELETE FROM sealed_rematerialise WHERE env_id = ? AND volume_name = ?`, envID, volume); err != nil {
		return fmt.Errorf("clearing the rematerialise mark of %s: %w", volume, err)
	}
	return nil
}

// TPMEnvironment is one environment whose sealed volumes sit on a TPM-unlocked root, with the state
// the last check recorded.
type TPMEnvironment struct {
	EnvID         string
	Root          string
	VerifiedState string
}

// TPMEnvironments lists every environment opted into TPM storage, for the monitor.
func (s *sealedStore) TPMEnvironments(ctx context.Context) ([]TPMEnvironment, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT env_id, root, verified_state FROM sealed_storage_envs WHERE mode = ? ORDER BY env_id LIMIT 1000`, docker.AtRestTPM)
	if err != nil {
		return nil, fmt.Errorf("listing TPM sealed storage environments: %w", err)
	}
	defer rows.Close() //nolint:errcheck // a close failure after a full read changes nothing
	var out []TPMEnvironment
	for rows.Next() {
		var e TPMEnvironment
		if err := rows.Scan(&e.EnvID, &e.Root, &e.VerifiedState); err != nil {
			return nil, fmt.Errorf("reading a TPM sealed storage environment: %w", err)
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading TPM sealed storage environments: %w", err)
	}
	return out, nil
}

// SetVerified records what the monitor found at the sealed root of envID. It only touches a row
// that is still in TPM mode, so a mode change racing a check is not overwritten.
func (s *sealedStore) SetVerified(ctx context.Context, envID, state string, at time.Time) error {
	if _, err := s.db.ExecContext(ctx,
		`UPDATE sealed_storage_envs SET verified_state = ?, verified_at = ? WHERE env_id = ? AND mode = ?`,
		state, at.UTC().Format(time.RFC3339), envID, docker.AtRestTPM); err != nil {
		return fmt.Errorf("recording the sealed storage state of %s: %w", envID, err)
	}
	return nil
}

// SetVerification records the result of a setup check on envID, creating a plain row when there
// is none. It never touches mode or the monitor's verified_state: a check is informational and must
// not change what a deploy or the outage alert reads.
func (s *sealedStore) SetVerification(ctx context.Context, envID string, v SealedVerification, updatedBy string) error {
	checks := ""
	if v.Checks != nil {
		b, err := json.Marshal(v.Checks)
		if err != nil {
			return fmt.Errorf("encoding the verification checks: %w", err)
		}
		checks = string(b)
	}
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO sealed_storage_envs (env_id, mode, root, verification, verification_by, verification_root, verification_at, verification_checks, updated_by, updated_at)
		VALUES (?, ?, '', ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (env_id) DO UPDATE SET verification = excluded.verification, verification_by = excluded.verification_by,
			verification_root = excluded.verification_root, verification_at = excluded.verification_at,
			verification_checks = excluded.verification_checks`,
		envID, docker.AtRestPlain, v.State, v.By, v.Root, v.At, checks, updatedBy, time.Now().UTC().Format(time.RFC3339)); err != nil {
		return fmt.Errorf("recording the sealed storage verification of %s: %w", envID, err)
	}
	return nil
}

// AgentKind returns envID's connection type and the install kind its agent reported, so only an
// environment behind a native agent is offered the agent setup.
func (s *sealedStore) AgentKind(ctx context.Context, envID string) (string, string, error) {
	var connType string
	var kind sql.NullString
	err := s.db.QueryRowContext(ctx, `SELECT connection_type, agent_install_kind FROM environments WHERE id = ?`, envID).Scan(&connType, &kind)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", nil
	}
	if err != nil {
		return "", "", fmt.Errorf("reading the connection of %s: %w", envID, err)
	}
	return connType, kind.String, nil
}

// EnvironmentIDs lists every environment id, for the startup sweep of leftover helpers.
func (s *sealedStore) EnvironmentIDs(ctx context.Context) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id FROM environments ORDER BY id LIMIT 1000`)
	if err != nil {
		return nil, fmt.Errorf("listing environments: %w", err)
	}
	defer rows.Close() //nolint:errcheck // a close failure after a full read changes nothing
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("reading an environment id: %w", err)
		}
		out = append(out, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading environment ids: %w", err)
	}
	return out, nil
}
