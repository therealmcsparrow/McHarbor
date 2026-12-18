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
	secretAPIToken:   `SELECT name, api_token_secret_id, api_token FROM git_repos WHERE id = ?`,
	secretPassphrase: `SELECT name, ssh_passphrase_secret_id, ssh_passphrase FROM git_repos WHERE id = ?`,
}

// repoSecretFields names the catalogue field each write-only secret is linked through.
var repoSecretFields = map[repoSecret]string{secretAPIToken: fieldAPIToken, secretPassphrase: fieldPassphrase}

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
	var name string
	var secretID, legacy sql.NullString
	err := s.db.QueryRowContext(ctx, readSecretQueries[which], repoID).Scan(&name, &secretID, &legacy)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("git: reading repository secret: %w", err)
	}
	value, err := s.readLinked(ctx, repoID, name, repoSecretFields[which], secretID, legacy.String)
	if err != nil {
		return "", fmt.Errorf("git: reading repository secret: %w", err)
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
//
// A field that is linked keeps its link unless the request names an own value, a secret or an
// unlink for it, so an empty value from an untouched form never clears it. A newly linked key
// cannot be read here, so a pair holding it is checked at its first sync; a newly linked
// passphrase is read from its secret and checked against the key now.
func (s *Service) resolveUpdateSecrets(
	ctx context.Context, id, authType string, input UpdateRepoInput, newCred bool, credRef string, plan *linkPlan,
) (updateSecrets, error) {
	out := updateSecrets{writes: map[repoSecret]string{}}
	if authType != "ssh_key" {
		out.writes[secretAPIToken] = ""
		out.writes[secretPassphrase] = ""
		out.keyToCheck = credentialForCheck(newCred, &credRef)
		return out, nil
	}
	tokenWrite := ownWrite(input.APIToken, plan.apiToken)
	passWrite := ownWrite(input.SSHPassphrase, plan.passphrase)
	unlinkedPass := plan.passphrase.unlink && plan.passphrase.linked && passWrite == nil

	switch {
	case passWrite != nil:
		out.passphrase = *passWrite
	case plan.passphrase.secretID != "":
		// A newly linked passphrase is read from its secret, so the key is checked against it.
		linked, err := s.linkedValue(ctx, plan.passphrase)
		if err != nil {
			return out, err
		}
		out.passphrase = linked
	case unlinkedPass:
		// An unlinked passphrase is empty.
	default:
		if newCred {
			stored, err := s.passphraseFor(ctx, id)
			if err != nil {
				return out, err
			}
			out.passphrase = stored
		}
	}
	passChanged := passWrite != nil || unlinkedPass || plan.passphrase.secretID != ""
	skipKey := plan.credential.secretID != ""
	switch {
	case skipKey:
	case newCred:
		out.keyToCheck = &credRef
	case passChanged:
		stored, err := s.credentialFor(ctx, id)
		if err != nil {
			return out, err
		}
		if stored != "" {
			out.keyToCheck = &stored
		}
	}
	if tokenWrite != nil {
		enc, err := s.encryptOptional(*tokenWrite)
		if err != nil {
			return out, err
		}
		out.writes[secretAPIToken] = enc
	}
	if passWrite != nil {
		enc, err := s.encryptOptional(*passWrite)
		if err != nil {
			return out, err
		}
		out.writes[secretPassphrase] = enc
	}
	return out, nil
}

// ownWrite returns the own value an update writes to a sidecar secret, or nil to leave the
// column alone: nothing sent, a secret being linked instead, or an empty value on a linked field.
func ownWrite(value *string, f fieldPlan) *string {
	if value == nil || f.secretID != "" || (f.linked && *value == "") {
		return nil
	}
	return value
}

// execer is the part of a transaction storeUpdateSecrets writes through.
type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// storeUpdateSecrets writes the changed secrets and unlinks their vault copies, so the next
// adoption pass picks up the new value and the old system secret is pruned.
func storeUpdateSecrets(ctx context.Context, tx execer, id string, want updateSecrets) error {
	for _, which := range []repoSecret{secretAPIToken, secretPassphrase} {
		value, ok := want.writes[which]
		if !ok {
			continue
		}
		if _, err := tx.ExecContext(ctx, writeSecretQueries[which], value, id); err != nil {
			return fmt.Errorf("updating repository secret: %w", err)
		}
	}
	return nil
}
