// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package git

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// repoSecret names one of the write-only secrets stored beside an SSH deploy key.
type repoSecret int

const (
	secretAPIToken repoSecret = iota
	secretPassphrase
)

// readSecretQueries and writeSecretQueries are fixed per secret, so no column name is ever
// built from input.
var readSecretQueries = map[repoSecret]string{ //nolint:gosec // G101: SQL naming the token columns, not a credential
	secretAPIToken:   `SELECT api_token_secret_id, api_token FROM git_repos WHERE id = ?`,
	secretPassphrase: `SELECT ssh_passphrase_secret_id, ssh_passphrase FROM git_repos WHERE id = ?`,
}

var writeSecretQueries = map[repoSecret]string{ //nolint:gosec // G101: SQL naming the token columns, not a credential
	secretAPIToken:   `UPDATE git_repos SET api_token = ?, api_token_secret_id = NULL WHERE id = ?`,
	secretPassphrase: `UPDATE git_repos SET ssh_passphrase = ?, ssh_passphrase_secret_id = NULL WHERE id = ?`,
}

// encryptOptional encrypts a newly supplied secret; an empty value stays empty so "not set"
// is never stored as ciphertext of nothing.
func (s *Service) encryptOptional(plaintext string) (string, error) {
	if plaintext == "" {
		return "", nil
	}
	ciphertext, err := s.enc.Encrypt(plaintext)
	if err != nil {
		return "", fmt.Errorf("encrypting repository secret: %w", err)
	}
	return ciphertext, nil
}

// readRepoSecret returns a stored secret in plain text, through the vault once it is adopted.
// Unlike the legacy credential read it fails loudly: a token that cannot be decrypted must not
// travel to a forge as ciphertext.
func (s *Service) readRepoSecret(ctx context.Context, repoID string, which repoSecret) (string, error) {
	var secretID, legacy sql.NullString
	err := s.db.QueryRowContext(ctx, readSecretQueries[which], repoID).Scan(&secretID, &legacy)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("git: reading repository secret: %w", err)
	}
	if s.vault != nil {
		value, err := s.vault.ReadThrough(ctx, secretID, legacy.String)
		if err != nil {
			return "", fmt.Errorf("git: reading repository secret: %w", err)
		}
		return value, nil
	}
	if legacy.String == "" {
		return "", nil
	}
	value, err := s.enc.Decrypt(legacy.String)
	if err != nil {
		return "", fmt.Errorf("git: decrypting repository secret: %w", err)
	}
	return value, nil
}

// apiTokenFor returns the forge API token stored beside a repository's SSH key, or "".
func (s *Service) apiTokenFor(ctx context.Context, repoID string) (string, error) {
	return s.readRepoSecret(ctx, repoID, secretAPIToken)
}

// passphraseFor returns the passphrase that opens a repository's SSH key, or "".
func (s *Service) passphraseFor(ctx context.Context, repoID string) (string, error) {
	return s.readRepoSecret(ctx, repoID, secretPassphrase)
}

// updateSecrets is what an update decided about the token and passphrase: the key and
// passphrase to validate, and the ciphertexts to write.
type updateSecrets struct {
	keyToCheck *string
	passphrase string
	writes     map[repoSecret]string
}

// resolveUpdateSecrets works out which key and passphrase an update must validate together.
// A new passphrase is checked against the stored key, so a typo is refused at save time rather
// than at the next sync.
func (s *Service) resolveUpdateSecrets(
	ctx context.Context, id, authType string, input UpdateRepoInput, newCred bool, credRef string,
) (updateSecrets, error) {
	out := updateSecrets{writes: map[repoSecret]string{}}
	if authType != "ssh_key" {
		out.writes[secretAPIToken] = ""
		out.writes[secretPassphrase] = ""
		out.keyToCheck = credentialForCheck(newCred, &credRef)
		return out, nil
	}
	if input.SSHPassphrase != nil {
		out.passphrase = *input.SSHPassphrase
	} else {
		stored, err := s.passphraseFor(ctx, id)
		if err != nil {
			return out, err
		}
		out.passphrase = stored
	}
	switch {
	case newCred:
		out.keyToCheck = &credRef
	case input.SSHPassphrase != nil:
		if stored := s.credentialFor(ctx, id); stored != "" {
			out.keyToCheck = &stored
		}
	}
	if input.APIToken != nil {
		enc, err := s.encryptOptional(*input.APIToken)
		if err != nil {
			return out, err
		}
		out.writes[secretAPIToken] = enc
	}
	if input.SSHPassphrase != nil {
		enc, err := s.encryptOptional(*input.SSHPassphrase)
		if err != nil {
			return out, err
		}
		out.writes[secretPassphrase] = enc
	}
	return out, nil
}

// storeUpdateSecrets writes the changed secrets and unlinks their vault copies, so the next
// adoption pass picks up the new value and the old system secret is pruned.
func (s *Service) storeUpdateSecrets(ctx context.Context, id string, want updateSecrets) error {
	for _, which := range []repoSecret{secretAPIToken, secretPassphrase} {
		value, ok := want.writes[which]
		if !ok {
			continue
		}
		if _, err := s.db.ExecContext(ctx, writeSecretQueries[which], value, id); err != nil {
			return fmt.Errorf("updating repository secret: %w", err)
		}
	}
	return nil
}
