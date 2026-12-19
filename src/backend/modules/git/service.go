// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package git

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/rs/xid"

	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

// Repo represents a git repository stored in the database.
type Repo struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	URL           string `json:"url"`
	Branch        string `json:"branch"`
	Path          string `json:"path"`          // path to compose file within repo
	AuthType      string `json:"authType"`      // none, token, ssh_key, basic
	CredentialRef string `json:"credentialRef"` // encrypted credential reference
	// HostKeys are the operator's pinned SSH host keys (known_hosts lines or SHA256
	// fingerprints). A host key is public, so it is stored and returned in plain text.
	HostKeys string `json:"hostKeys"`
	// APITokenSet and SSHPassphraseSet say whether the write-only forge API token and key
	// passphrase are stored; neither value is ever returned.
	APITokenSet      bool `json:"apiTokenSet"`
	SSHPassphraseSet bool `json:"sshPassphraseSet"`
	// The Link fields name the vault secret a credential links, or are null for an own value;
	// they never carry a value.
	CredentialRefLink *secrets.LinkView `json:"credentialRefLink"`
	APITokenLink      *secrets.LinkView `json:"apiTokenLink"`
	SSHPassphraseLink *secrets.LinkView `json:"sshPassphraseLink"`
	AutoSync          bool              `json:"autoSync"`
	SyncInterval      int               `json:"syncInterval"` // seconds between syncs
	LastSyncAt        string            `json:"lastSyncAt"`
	LastSyncError     string            `json:"lastSyncError"`
	CreatedAt         string            `json:"createdAt"`
	UpdatedAt         string            `json:"updatedAt"`
	// EnvironmentName, LastDeployStatus and LastDeployCommit are joined in
	// ListRepos only — RepoByID leaves them nil.
	EnvironmentName  *string `json:"environmentName,omitempty"`
	LastDeployStatus *string `json:"lastDeployStatus,omitempty"`
	LastDeployCommit *string `json:"lastDeployCommit,omitempty"`
}

// Deployment represents a deployment triggered from a git sync.
type Deployment struct {
	ID        string `json:"id"`
	RepoID    string `json:"repoId"`
	CommitSHA string `json:"commitSha"`
	Branch    string `json:"branch"`
	Status    string `json:"status"` // pending, deploying, success, failed
	Message   string `json:"message"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

// CreateRepoInput is the request body for adding a repository.
type CreateRepoInput struct {
	Name          string `json:"name"`
	URL           string `json:"url"`
	Branch        string `json:"branch"`
	Path          string `json:"path"`
	AuthType      string `json:"authType"`
	CredentialRef string `json:"credentialRef"`
	HostKeys      string `json:"hostKeys"`
	// APIToken is the forge API token an ssh_key repository uses to open pull requests and
	// post comments, since its deploy key cannot. SSHPassphrase opens an encrypted key.
	APIToken      string `json:"apiToken"`
	SSHPassphrase string `json:"sshPassphrase"`
	// The SecretID fields link the credential, API token or passphrase to a vault secret
	// instead of storing an own value; a field takes one or the other.
	CredentialRefSecretID string `json:"credentialRefSecretId"`
	APITokenSecretID      string `json:"apiTokenSecretId"`
	SSHPassphraseSecretID string `json:"sshPassphraseSecretId"`
	AutoSync              bool   `json:"autoSync"`
	SyncInterval          int    `json:"syncInterval"`
}

// UpdateRepoInput is the request body for updating a repository.
type UpdateRepoInput struct {
	Name          *string `json:"name"`
	URL           *string `json:"url"`
	Branch        *string `json:"branch"`
	Path          *string `json:"path"`
	AuthType      *string `json:"authType"`
	CredentialRef *string `json:"credentialRef"`
	HostKeys      *string `json:"hostKeys"`
	// APIToken and SSHPassphrase are kept when absent and cleared by an empty string.
	APIToken      *string `json:"apiToken"`
	SSHPassphrase *string `json:"sshPassphrase"`
	// SecretID links a field to a vault secret; Unlink drops a link. An empty own value on a
	// linked field leaves the link alone, so a form that did not touch it cannot unlink it.
	CredentialRefSecretID string `json:"credentialRefSecretId"`
	APITokenSecretID      string `json:"apiTokenSecretId"`
	SSHPassphraseSecretID string `json:"sshPassphraseSecretId"`
	CredentialRefUnlink   bool   `json:"credentialRefUnlink"`
	APITokenUnlink        bool   `json:"apiTokenUnlink"`
	SSHPassphraseUnlink   bool   `json:"sshPassphraseUnlink"`
	AutoSync              *bool  `json:"autoSync"`
	SyncInterval          *int   `json:"syncInterval"`
}

// Service handles git repository database operations.
type Service struct {
	db  *sql.DB
	enc *encryption.Service
	// vault reads this module's adopted credential through the secrets vault
	// once Phase 5b's start-up backfill has linked it, and falls back to the
	// legacy column until then. Built here rather than injected: every
	// construction site already supplies the database and the encryption
	// service, and a service built without it would quietly read the legacy
	// column forever.
	vault *secrets.Service
}

// NewService creates a new git service.
func NewService(db *sql.DB, enc *encryption.Service) *Service {
	svc := &Service{db: db, enc: enc}
	if db != nil && enc != nil {
		svc.vault = secrets.NewService(db, enc, nil)
	}
	return svc
}

// ListReposContext returns all git repos with pagination, bounded by ctx.
func (s *Service) ListReposContext(ctx context.Context, page, perPage int) ([]Repo, int64, error) {
	var total int64
	err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM git_repos").Scan(&total)
	if err != nil {
		return nil, 0, fmt.Errorf("counting git repos: %w", err)
	}

	offset := (page - 1) * perPage
	rows, err := s.db.QueryContext(ctx,
		`SELECT g.id, g.name, g.url, g.branch, g.path, g.auth_type, g.credential_ref, g.host_keys,
		        g.api_token, g.ssh_passphrase, g.auto_sync,
		        g.sync_interval, g.last_sync_at, g.last_sync_error, g.created_at, g.updated_at,
		        ge.name,
		        COALESCE(g.credential_secret_id, ''), COALESCE(g.api_token_secret_id, ''), COALESCE(g.ssh_passphrase_secret_id, ''),
		        (SELECT d.status FROM git_deployments d WHERE d.repo_id = g.id ORDER BY d.created_at DESC, d.id DESC LIMIT 1),
		        (SELECT d.commit_sha FROM git_deployments d WHERE d.repo_id = g.id ORDER BY d.created_at DESC, d.id DESC LIMIT 1)
		 FROM git_repos g
		 LEFT JOIN environments ge ON ge.id = g.env_id
		 ORDER BY g.name ASC LIMIT ? OFFSET ?`,
		perPage, offset,
	)
	if err != nil {
		return nil, 0, fmt.Errorf("querying git repos: %w", err)
	}
	defer closeRows(rows)

	var items []Repo
	var pointers []repoPointers
	for rows.Next() {
		var r Repo
		var branch, path, authType, credRef, lastSyncAt, lastSyncError sql.NullString
		var apiToken, passphrase sql.NullString
		var autoSync sql.NullBool
		var syncInterval sql.NullInt64
		var envName, lastDeployStatus, lastDeployCommit sql.NullString
		var ptr repoPointers
		if err := rows.Scan(&r.ID, &r.Name, &r.URL, &branch, &path, &authType, &credRef, &r.HostKeys,
			&apiToken, &passphrase, &autoSync, &syncInterval, &lastSyncAt, &lastSyncError, &r.CreatedAt, &r.UpdatedAt,
			&envName, &ptr.credential, &ptr.apiToken, &ptr.passphrase, &lastDeployStatus, &lastDeployCommit); err != nil {
			return nil, 0, fmt.Errorf("scanning git repo: %w", err)
		}
		r.Branch = branch.String
		r.Path = path.String
		r.AuthType = authType.String
		// Redact credential_ref in list responses — never expose secrets to the frontend
		if credRef.String != "" {
			r.CredentialRef = credentialMask
		}
		r.APITokenSet = apiToken.String != ""
		r.SSHPassphraseSet = passphrase.String != ""
		r.AutoSync = autoSync.Bool
		r.SyncInterval = int(syncInterval.Int64)
		r.LastSyncAt = lastSyncAt.String
		r.LastSyncError = lastSyncError.String
		if envName.Valid {
			v := envName.String
			r.EnvironmentName = &v
		}
		if lastDeployStatus.Valid {
			v := lastDeployStatus.String
			r.LastDeployStatus = &v
		}
		if lastDeployCommit.Valid {
			v := lastDeployCommit.String
			r.LastDeployCommit = &v
		}
		items = append(items, r)
		pointers = append(pointers, ptr)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterating git repos: %w", err)
	}
	closeRows(rows)
	// Link views read other rows, so they wait until this result set is released.
	for i := range items {
		if err := s.attachLinks(ctx, &items[i], pointers[i]); err != nil {
			return nil, 0, err
		}
	}

	if items == nil {
		items = []Repo{}
	}

	return items, total, nil
}

// RepoByID returns a single git repo.
func (s *Service) RepoByID(ctx context.Context, id string) (*Repo, error) {
	var r Repo
	var branch, path, authType, credRef, lastSyncAt, lastSyncError sql.NullString
	var apiToken, passphrase sql.NullString
	var autoSync sql.NullBool
	var syncInterval sql.NullInt64
	var ptr repoPointers

	err := s.db.QueryRowContext(ctx,
		`SELECT id, name, url, branch, path, auth_type, credential_ref, host_keys, api_token, ssh_passphrase,
		        auto_sync, sync_interval, last_sync_at, last_sync_error, created_at, updated_at,
		        COALESCE(credential_secret_id, ''), COALESCE(api_token_secret_id, ''), COALESCE(ssh_passphrase_secret_id, '')
		 FROM git_repos WHERE id = ?`, id,
	).Scan(&r.ID, &r.Name, &r.URL, &branch, &path, &authType, &credRef, &r.HostKeys, &apiToken, &passphrase,
		&autoSync, &syncInterval, &lastSyncAt, &lastSyncError, &r.CreatedAt, &r.UpdatedAt,
		&ptr.credential, &ptr.apiToken, &ptr.passphrase)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("querying git repo: %w", err)
	}

	r.Branch = branch.String
	r.Path = path.String
	r.AuthType = authType.String
	// Redact credential_ref in API responses — never expose secrets to the frontend
	if credRef.String != "" {
		r.CredentialRef = credentialMask
	}
	r.APITokenSet = apiToken.String != ""
	r.SSHPassphraseSet = passphrase.String != ""
	r.AutoSync = autoSync.Bool
	r.SyncInterval = int(syncInterval.Int64)
	r.LastSyncAt = lastSyncAt.String
	r.LastSyncError = lastSyncError.String
	if err := s.attachLinks(ctx, &r, ptr); err != nil {
		return nil, err
	}

	return &r, nil
}

// CreateRepo inserts a new git repo. Every refusal, including each link's own
// checks, runs before the row is written; a link that still fails afterwards
// removes the row again.
func (s *Service) CreateRepo(ctx context.Context, userID string, input CreateRepoInput) (*Repo, error) {
	id := xid.New().String()
	now := time.Now().UTC().Format(time.RFC3339)

	if input.Branch == "" {
		input.Branch = "main"
	}
	if input.AuthType == "" {
		input.AuthType = "none"
	}
	if err := refuseReferenceText(input.CredentialRef, input.APIToken, input.SSHPassphrase); err != nil {
		return nil, err
	}
	input.HostKeys = trimmedHostKeys(input.HostKeys)
	input.CredentialRefSecretID = trimmedID(input.CredentialRefSecretID)
	input.APITokenSecretID = trimmedID(input.APITokenSecretID)
	input.SSHPassphraseSecretID = trimmedID(input.SSHPassphraseSecretID)
	// The row does not exist yet, so the plan is checked with no row id and given the real one after.
	plan, err := s.planLinks(ctx, userID, "", input.Name, input.AuthType, repoPointers{}, planRequest{
		credSecretID: input.CredentialRefSecretID, tokenSecretID: input.APITokenSecretID, passSecretID: input.SSHPassphraseSecretID,
		credOwn: input.CredentialRef != "", tokenOwn: input.APIToken != "", passOwn: input.SSHPassphrase != "",
	})
	if err != nil {
		return nil, err
	}
	for _, f := range plan.fields() {
		f.target.RowID = id
	}
	if input.AuthType != "ssh_key" {
		// The token and passphrase exist only beside a deploy key; any other auth carries its own.
		input.APIToken, input.SSHPassphrase = "", ""
	}
	// A linked key is not readable here, so it is checked at its first sync; an own key is
	// parsed now, with the linked passphrase read from the secret being linked.
	var keyToCheck *string
	checkPassphrase := input.SSHPassphrase
	if input.CredentialRefSecretID == "" {
		keyToCheck = &input.CredentialRef
		if input.SSHPassphraseSecretID != "" && input.AuthType == "ssh_key" {
			if checkPassphrase, err = s.linkedValue(ctx, plan.passphrase); err != nil {
				return nil, err
			}
		}
	}
	if err := validateRepoAccess(input.URL, input.AuthType, input.HostKeys, keyToCheck, checkPassphrase); err != nil {
		return nil, err
	}
	apiToken, err := s.encryptOptional(input.APIToken)
	if err != nil {
		return nil, err
	}
	passphrase, err := s.encryptOptional(input.SSHPassphrase)
	if err != nil {
		return nil, err
	}

	// Encrypt credential_ref before storage
	credRef := input.CredentialRef
	if credRef != "" {
		encrypted, encErr := s.enc.Encrypt(credRef)
		if encErr != nil {
			return nil, fmt.Errorf("encrypting credential ref: %w", encErr)
		}
		credRef = encrypted
	}

	_, err = s.db.ExecContext(ctx,
		`INSERT INTO git_repos (id, name, url, branch, path, auth_type, credential_ref, host_keys, api_token, ssh_passphrase,
		 auto_sync, sync_interval, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, input.Name, input.URL, input.Branch, input.Path, input.AuthType,
		credRef, input.HostKeys, apiToken, passphrase, input.AutoSync, input.SyncInterval, now, now,
	)
	if err != nil {
		return nil, fmt.Errorf("inserting git repo: %w", err)
	}
	if s.vault != nil {
		if _, err := s.linkNewRow(ctx, userID, plan); err != nil {
			return nil, err
		}
	}

	return s.RepoByID(ctx, id)
}

// UpdateRepo modifies an existing git repo. Every refusal, including each
// link's own checks, runs before anything is written; an own value on a linked
// field replaces the link in the same transaction and never touches the user
// secret, and the returned LinkChanges say what happened to each link.
func (s *Service) UpdateRepo(ctx context.Context, userID, id string, input UpdateRepoInput) (*Repo, LinkChanges, error) {
	var changes LinkChanges
	existing, err := s.RepoByID(ctx, id)
	if err != nil {
		return nil, changes, err
	}
	if existing == nil {
		return nil, changes, nil
	}
	ptr, err := s.pointersOf(ctx, id)
	if err != nil {
		return nil, changes, err
	}

	now := time.Now().UTC().Format(time.RFC3339)

	name := existing.Name
	if input.Name != nil {
		name = *input.Name
	}
	url := existing.URL
	if input.URL != nil {
		url = *input.URL
	}
	branch := existing.Branch
	if input.Branch != nil {
		branch = *input.Branch
	}
	repoPath := existing.Path
	if input.Path != nil {
		repoPath = *input.Path
	}
	authType := existing.AuthType
	if input.AuthType != nil {
		authType = *input.AuthType
	}
	hostKeys := existing.HostKeys
	if input.HostKeys != nil {
		hostKeys = trimmedHostKeys(*input.HostKeys)
	}
	if err := refuseReferenceText(valueOf(input.CredentialRef), valueOf(input.APIToken), valueOf(input.SSHPassphrase)); err != nil {
		return nil, changes, err
	}
	// RepoByID returns the credential masked, so an update that sends no new one (or
	// sends the mask back) keeps the stored ciphertext rather than encrypting the mask.
	input.CredentialRefSecretID = trimmedID(input.CredentialRefSecretID)
	input.APITokenSecretID = trimmedID(input.APITokenSecretID)
	input.SSHPassphraseSecretID = trimmedID(input.SSHPassphraseSecretID)
	req := planRequest{
		credSecretID: input.CredentialRefSecretID, tokenSecretID: input.APITokenSecretID, passSecretID: input.SSHPassphraseSecretID,
		credUnlink: input.CredentialRefUnlink, tokenUnlink: input.APITokenUnlink, passUnlink: input.SSHPassphraseUnlink,
		credOwn:  input.CredentialRef != nil && *input.CredentialRef != "" && *input.CredentialRef != credentialMask,
		tokenOwn: input.APIToken != nil && *input.APIToken != "",
		passOwn:  input.SSHPassphrase != nil && *input.SSHPassphrase != "",
	}
	plan, err := s.planLinks(ctx, userID, id, existing.Name, authType, ptr, req)
	if err != nil {
		return nil, changes, err
	}
	// A linked credential keeps its link when the form sends it back empty or masked; a field
	// that is not linked keeps its older meaning, where an empty credential or token clears it.
	newCred := input.CredentialRef != nil && *input.CredentialRef != credentialMask &&
		input.CredentialRefSecretID == "" && (req.credOwn || !plan.credential.linked)
	var credRef string
	if newCred {
		credRef = *input.CredentialRef
	}
	want, err := s.resolveUpdateSecrets(ctx, id, authType, input, newCred, credRef, plan)
	if err != nil {
		return nil, changes, err
	}
	if err := validateRepoAccess(url, authType, hostKeys, want.keyToCheck, want.passphrase); err != nil {
		return nil, changes, err
	}
	plan.credential.wrote = newCred
	_, plan.apiToken.wrote = want.writes[secretAPIToken]
	_, plan.passphrase.wrote = want.writes[secretPassphrase]
	// Encrypt credential_ref before storage, always: the stored value is never sent back (only the
	// mask is), so input that looks sealed is a paste and must not be stored to open as another value.
	if credRef != "" {
		encrypted, encErr := s.enc.Encrypt(credRef)
		if encErr != nil {
			return nil, changes, fmt.Errorf("encrypting credential ref: %w", encErr)
		}
		credRef = encrypted
	}
	autoSync := existing.AutoSync
	if input.AutoSync != nil {
		autoSync = *input.AutoSync
	}
	syncInterval := existing.SyncInterval
	if input.SyncInterval != nil {
		syncInterval = *input.SyncInterval
	}

	// The row and its secrets are one transaction, so a refused write cannot leave a link
	// dropped (the own-value write clears the pointer) beside a column that never changed.
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, changes, fmt.Errorf("beginning git repo update: %w", err)
	}
	defer db.RollbackTx(tx)
	if newCred {
		_, err = tx.ExecContext(ctx,
			`UPDATE git_repos SET name = ?, url = ?, branch = ?, path = ?, auth_type = ?,
			 credential_ref = ?, credential_secret_id = NULL, host_keys = ?, auto_sync = ?, sync_interval = ?, updated_at = ? WHERE id = ?`,
			name, url, branch, repoPath, authType, credRef, hostKeys, autoSync, syncInterval, now, id,
		)
	} else {
		_, err = tx.ExecContext(ctx,
			`UPDATE git_repos SET name = ?, url = ?, branch = ?, path = ?, auth_type = ?,
			 host_keys = ?, auto_sync = ?, sync_interval = ?, updated_at = ? WHERE id = ?`,
			name, url, branch, repoPath, authType, hostKeys, autoSync, syncInterval, now, id,
		)
	}
	if err != nil {
		return nil, changes, fmt.Errorf("updating git repo: %w", err)
	}
	if err := storeUpdateSecrets(ctx, tx, id, want); err != nil {
		return nil, changes, err
	}
	if err := tx.Commit(); err != nil {
		return nil, changes, fmt.Errorf("committing git repo update: %w", err)
	}

	changes, err = s.applyPlan(ctx, userID, plan)
	if err != nil {
		// The column writes are committed, so the row comes back with the error
		// and the steps that did complete can be audited.
		repo, repoErr := s.RepoByID(ctx, id)
		if repoErr != nil {
			slog.Error("reading a repository after a failed link step", "id", id, "error", repoErr)
		}
		return repo, changes, err
	}
	repo, err := s.RepoByID(ctx, id)
	return repo, changes, err
}

// ErrRepoNotFound means no repository has the requested id.
var ErrRepoNotFound = errors.New("git repo not found")

// pointersOf reads the three vault pointer columns of one repository.
func (s *Service) pointersOf(ctx context.Context, id string) (repoPointers, error) {
	var p repoPointers
	err := s.db.QueryRowContext(ctx,
		`SELECT COALESCE(credential_secret_id, ''), COALESCE(api_token_secret_id, ''), COALESCE(ssh_passphrase_secret_id, '')
		 FROM git_repos WHERE id = ?`, id,
	).Scan(&p.credential, &p.apiToken, &p.passphrase)
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrRepoNotFound
	}
	if err != nil {
		return p, fmt.Errorf("reading git repo pointers: %w", err)
	}
	return p, nil
}

// DeleteRepo removes a git repo. Its link references go first, so a failure
// leaves a row that can be deleted again, and a deleted repository never keeps
// a vault secret undeletable.
func (s *Service) DeleteRepo(ctx context.Context, id string) error {
	ptr, err := s.pointersOf(ctx, id)
	if err != nil {
		return err
	}
	if err := s.dropLinkReferences(ctx, id, ptr); err != nil {
		return err
	}
	result, err := s.db.ExecContext(ctx, "DELETE FROM git_repos WHERE id = ?", id)
	if err != nil {
		return fmt.Errorf("deleting git repo: %w", err)
	}
	if db.RowsAffected(result) == 0 {
		return ErrRepoNotFound
	}
	return nil
}

// MarkSynced updates the sync timestamp for a repo.
func (s *Service) MarkSynced(ctx context.Context, id string, syncError string) error {
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := s.db.ExecContext(ctx,
		"UPDATE git_repos SET last_sync_at = ?, last_sync_error = ?, updated_at = ? WHERE id = ?",
		now, syncError, now, id,
	)
	return err
}

// ListDeployments returns deployments for a repo with pagination.
func (s *Service) ListDeployments(ctx context.Context, repoID string, page, perPage int) ([]Deployment, int64, error) {
	var total int64
	err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM git_deployments WHERE repo_id = ?", repoID).Scan(&total)
	if err != nil {
		return nil, 0, fmt.Errorf("counting deployments: %w", err)
	}

	offset := (page - 1) * perPage
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, repo_id, commit_sha, branch, status, message, created_at, updated_at
		 FROM git_deployments WHERE repo_id = ? ORDER BY created_at DESC LIMIT ? OFFSET ?`,
		repoID, perPage, offset,
	)
	if err != nil {
		return nil, 0, fmt.Errorf("querying deployments: %w", err)
	}
	defer closeRows(rows)

	var items []Deployment
	for rows.Next() {
		var d Deployment
		var commitSha, branch, message sql.NullString
		if err := rows.Scan(&d.ID, &d.RepoID, &commitSha, &branch, &d.Status, &message,
			&d.CreatedAt, &d.UpdatedAt); err != nil {
			return nil, 0, fmt.Errorf("scanning deployment: %w", err)
		}
		d.CommitSHA = commitSha.String
		d.Branch = branch.String
		d.Message = message.String
		items = append(items, d)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterating deployments: %w", err)
	}

	if items == nil {
		items = []Deployment{}
	}

	return items, total, nil
}

// CreateDeployment records a new deployment.
func (s *Service) CreateDeployment(ctx context.Context, repoID, commitSHA, branch, status, message string) (*Deployment, error) {
	id := xid.New().String()
	now := time.Now().UTC().Format(time.RFC3339)

	_, err := s.db.ExecContext(ctx,
		`INSERT INTO git_deployments (id, repo_id, commit_sha, branch, status, message, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		id, repoID, commitSHA, branch, status, message, now, now,
	)
	if err != nil {
		return nil, fmt.Errorf("inserting deployment: %w", err)
	}

	return &Deployment{
		ID: id, RepoID: repoID, CommitSHA: commitSHA, Branch: branch,
		Status: status, Message: message, CreatedAt: now, UpdatedAt: now,
	}, nil
}

// closeRows releases a result set and logs a failed Close, which a deferred call cannot return.
func closeRows(rows *sql.Rows) {
	if err := rows.Close(); err != nil {
		slog.Warn("git: closing rows", "error", err)
	}
}
