// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"database/sql"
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
