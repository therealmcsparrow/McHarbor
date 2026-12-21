// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/rs/xid"

	"github.com/therealmcsparrow/mcharbor/core/db"
	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
)

// The three ways a source's values reach a deploy. Copy is the default because it keeps a deploy
// working while the external manager is down; live is for values that must never rest here.
const (
	SourceModeCopy  = "copy"
	SourceModeCache = "cache"
	SourceModeLive  = "live"
)

const (
	defaultCacheTTL = 300
	minCacheTTL     = 10
	maxCacheTTL     = 86400
	maxConfigKeys   = 32
	maxConfigValue  = 2048
)

var (
	sourceNameRe   = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)
	providerTypeRe = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)
	configKeyRe    = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)
	// idShapedRe is the shape of a source id (an xid). A name of that shape is refused, so a
	// reference's source segment can never mean one source by name and another by id.
	idShapedRe = regexp.MustCompile(`^[0-9a-v]{20}$`)
	// credentialKeyRe names config keys that would carry a login. A source's login lives in one
	// vault secret, so a config map holding one of these is refused rather than stored in clear.
	credentialKeyRe = regexp.MustCompile(`(token|password|passwd|secret_id|client_secret|private_key|credential|api_key|apikey|access_key)`)
)

// Source store errors; the handler maps each onto an i18n code.
var (
	ErrSourceInvalid            = errors.New("secrets: invalid external source")
	ErrSourceCredentialsInline  = errors.New("secrets: an external source's login must be a vault secret, not a setting")
	ErrSourceCredentialsMissing = errors.New("secrets: the external source's credentials secret does not exist")
	ErrSourceNotFound           = errors.New("secrets: external source not found")
	ErrSourceDuplicate          = errors.New("secrets: an external source with that name exists")
)

// SecretSource is one configured external secret manager. Config holds only non-secret settings
// (address, mount, project); the login is the vault secret CredentialsSecretID points at.
// EnvironmentID scopes the source: nil is installation-wide, otherwise only that environment's
// resources may reference it and secrets.use is checked in that environment.
type SecretSource struct {
	ID                  string            `json:"id"`
	Name                string            `json:"name"`
	ProviderType        string            `json:"providerType"`
	EnvironmentID       *string           `json:"environmentId,omitempty"`
	Config              map[string]string `json:"config"`
	CredentialsSecretID string            `json:"credentialsSecretId"`
	Mode                string            `json:"mode"`
	CacheTTLSeconds     int               `json:"cacheTtlSeconds"`
	LastTestAt          *string           `json:"lastTestAt,omitempty"`
	LastTestOK          *bool             `json:"lastTestOk,omitempty"`
	LastTestCode        string            `json:"lastTestCode,omitempty"`
	CreatedBy           string            `json:"createdBy"`
	CreatedAt           string            `json:"createdAt"`
	UpdatedAt           string            `json:"updatedAt"`
	// Available reports whether an installed plugin serves ProviderType right now.
	Available bool `json:"available"`
}

// envID is the source's environment, "" for an installation-wide source.
func (s *SecretSource) envID() string {
	if s.EnvironmentID == nil {
		return ""
	}
	return *s.EnvironmentID
}

// SourceRequest is the body of creating or replacing a source. It has no field for a plaintext
// login on purpose: the only way to give a source credentials is a vault secret id.
type SourceRequest struct {
	Name                string            `json:"name"`
	ProviderType        string            `json:"providerType"`
	EnvironmentID       string            `json:"environmentId"`
	Config              map[string]string `json:"config"`
	CredentialsSecretID string            `json:"credentialsSecretId"`
	Mode                string            `json:"mode"`
	CacheTTLSeconds     int               `json:"cacheTtlSeconds"`
}

// secretExists is the slice of the vault the store needs to hold a source to a real credential.
type secretExists interface {
	EnvironmentOf(ctx context.Context, id string) (envID string, found bool, err error)
}

// SourceStore owns every read and write of secret_sources, its copies and its approvals.
type SourceStore struct {
	db    *sql.DB
	vault secretExists
	now   func() time.Time
}

// NewSourceStore builds the store over the database and the vault lookup that checks credentials.
func NewSourceStore(database *sql.DB, vault secretExists) *SourceStore {
	return &SourceStore{db: database, vault: vault, now: time.Now}
}

func (s *SourceStore) stamp() string { return s.now().UTC().Format(time.RFC3339) }

// normalize validates a request and fills its defaults; it is the one place the rules live.
func (s *SourceStore) normalize(ctx context.Context, req *SourceRequest) error {
	req.Name = strings.TrimSpace(req.Name)
	req.ProviderType = strings.TrimSpace(req.ProviderType)
	req.EnvironmentID = strings.TrimSpace(req.EnvironmentID)
	if !sourceNameRe.MatchString(req.Name) || idShapedRe.MatchString(req.Name) || !providerTypeRe.MatchString(req.ProviderType) {
		return ErrSourceInvalid
	}
	if len(req.EnvironmentID) > 64 {
		return ErrSourceInvalid
	}
	if req.Config == nil {
		req.Config = map[string]string{}
	}
	if len(req.Config) > maxConfigKeys {
		return ErrSourceInvalid
	}
	for k, v := range req.Config {
		if !configKeyRe.MatchString(k) || len(v) > maxConfigValue {
			return ErrSourceInvalid
		}
		if credentialKeyRe.MatchString(k) {
			return ErrSourceCredentialsInline
		}
	}
	switch req.Mode {
	case "":
		req.Mode = SourceModeCopy
	case SourceModeCopy, SourceModeCache, SourceModeLive:
	default:
		return ErrSourceInvalid
	}
	switch {
	case req.Mode != SourceModeCache, req.CacheTTLSeconds == 0:
		req.CacheTTLSeconds = defaultCacheTTL
	case req.CacheTTLSeconds < minCacheTTL || req.CacheTTLSeconds > maxCacheTTL:
		return ErrSourceInvalid
	}
	req.CredentialsSecretID = strings.TrimSpace(req.CredentialsSecretID)
	if req.CredentialsSecretID == "" {
		return ErrSourceCredentialsMissing
	}
	_, found, err := s.vault.EnvironmentOf(ctx, req.CredentialsSecretID)
	if err != nil {
		return fmt.Errorf("checking the source's credentials secret: %w", err)
	}
	if !found {
		return ErrSourceCredentialsMissing
	}
	return nil
}

const sourceColumns = `id, name, provider_type, environment_id, config, credentials_secret_id, mode, cache_ttl_seconds,
	last_test_at, last_test_ok, last_test_code, created_by, created_at, updated_at`

func scanSource(row interface{ Scan(...any) error }) (*SecretSource, error) {
	var (
		src      SecretSource
		env      sql.NullString
		config   string
		testAt   sql.NullString
		testOK   sql.NullInt64
		testCode sql.NullString
	)
	if err := row.Scan(&src.ID, &src.Name, &src.ProviderType, &env, &config, &src.CredentialsSecretID, &src.Mode,
		&src.CacheTTLSeconds, &testAt, &testOK, &testCode, &src.CreatedBy, &src.CreatedAt, &src.UpdatedAt); err != nil {
		return nil, err
	}
	if env.Valid && env.String != "" {
		src.EnvironmentID = &env.String
	}
	src.Config = map[string]string{}
	if err := json.Unmarshal([]byte(config), &src.Config); err != nil {
		return nil, fmt.Errorf("reading source %s config: %w", src.ID, err)
	}
	if testAt.Valid {
		src.LastTestAt = &testAt.String
	}
	if testOK.Valid {
		ok := testOK.Int64 == 1
		src.LastTestOK = &ok
	}
	src.LastTestCode = testCode.String
	return &src, nil
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// List returns every source by name.
func (s *SourceStore) List(ctx context.Context) ([]SecretSource, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+sourceColumns+` FROM secret_sources ORDER BY name LIMIT 1000`)
	if err != nil {
		return nil, fmt.Errorf("listing external sources: %w", err)
	}
	defer rows.Close() //nolint:errcheck // a close failure after a full read changes nothing
	out := []SecretSource{}
	for rows.Next() {
		src, err := scanSource(rows)
		if err != nil {
			return nil, fmt.Errorf("scanning external source: %w", err)
		}
		out = append(out, *src)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading external sources: %w", err)
	}
	return out, nil
}

// ByRef finds a source by id or by name. Names can never have an id's shape, so the two
// cannot collide.
func (s *SourceStore) ByRef(ctx context.Context, ref string) (*SecretSource, error) {
	src, err := scanSource(s.db.QueryRowContext(ctx,
		`SELECT `+sourceColumns+` FROM secret_sources WHERE id = ? OR name = ? LIMIT 1`, ref, ref))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrSourceNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("loading external source: %w", err)
	}
	return src, nil
}

// Create stores a new source after validating it.
func (s *SourceStore) Create(ctx context.Context, userID string, req SourceRequest) (*SecretSource, error) {
	if err := s.normalize(ctx, &req); err != nil {
		return nil, err
	}
	config, err := json.Marshal(req.Config)
	if err != nil {
		return nil, fmt.Errorf("encoding source config: %w", err)
	}
	id, now := xid.New().String(), s.stamp()
	if _, err := s.db.ExecContext(ctx, `INSERT INTO secret_sources (id, name, provider_type, environment_id, config,
		credentials_secret_id, mode, cache_ttl_seconds, created_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, req.Name, req.ProviderType, nullable(req.EnvironmentID), string(config), req.CredentialsSecretID, req.Mode,
		req.CacheTTLSeconds, userID, now, now); err != nil {
		if isUniqueErr(err) {
			return nil, ErrSourceDuplicate
		}
		return nil, fmt.Errorf("creating external source: %w", err)
	}
	return s.ByRef(ctx, id)
}

// Update replaces a source's settings. Its copies are dropped, because they were fetched under
// settings that no longer hold; approvals stay, since they name references, not settings.
func (s *SourceStore) Update(ctx context.Context, id string, req SourceRequest) (*SecretSource, error) {
	if err := s.normalize(ctx, &req); err != nil {
		return nil, err
	}
	config, err := json.Marshal(req.Config)
	if err != nil {
		return nil, fmt.Errorf("encoding source config: %w", err)
	}
	res, err := s.db.ExecContext(ctx, `UPDATE secret_sources SET name = ?, provider_type = ?, environment_id = ?, config = ?,
		credentials_secret_id = ?, mode = ?, cache_ttl_seconds = ?, updated_at = ? WHERE id = ?`,
		req.Name, req.ProviderType, nullable(req.EnvironmentID), string(config), req.CredentialsSecretID, req.Mode,
		req.CacheTTLSeconds, s.stamp(), id)
	if err != nil {
		if isUniqueErr(err) {
			return nil, ErrSourceDuplicate
		}
		return nil, fmt.Errorf("updating external source: %w", err)
	}
	if db.RowsAffected(res) == 0 {
		return nil, ErrSourceNotFound
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM secret_source_copies WHERE source_id = ?`, id); err != nil {
		return nil, fmt.Errorf("dropping external source copies: %w", err)
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM secret_copy_leak_prints WHERE source_id = ?`, id); err != nil {
		return nil, fmt.Errorf("dropping external copy prints: %w", err)
	}
	return s.ByRef(ctx, id)
}

// Delete removes a source with its copies and approvals. Each approval is first written to
// secret_source_orphans, because an approval is the only record that a resource saved a reference
// to the source, and the report on references to a removed source reads it from there.
func (s *SourceStore) Delete(ctx context.Context, id string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("deleting external source: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // a no-op after Commit
	if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO secret_source_orphans
		(source_name, ref, resource_type, resource_id, environment_id, removed_at)
		SELECT src.name, a.ref, a.resource_type, a.resource_id, a.environment_id, ?
		FROM secret_source_approvals a JOIN secret_sources src ON src.id = a.source_id WHERE a.source_id = ?`,
		s.stamp(), id); err != nil {
		return fmt.Errorf("keeping the references of a removed external source: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM secret_source_copies WHERE source_id = ?`, id); err != nil {
		return fmt.Errorf("deleting external source copies: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM secret_source_approvals WHERE source_id = ?`, id); err != nil {
		return fmt.Errorf("deleting external source approvals: %w", err)
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM secret_sources WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("deleting external source: %w", err)
	}
	if db.RowsAffected(res) == 0 {
		return ErrSourceNotFound
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("deleting external source: %w", err)
	}
	return nil
}

// RecordTest stamps the outcome of the last connection test.
func (s *SourceStore) RecordTest(ctx context.Context, id string, ok bool, code string) error {
	okInt := 0
	if ok {
		okInt = 1
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE secret_sources SET last_test_at = ?, last_test_ok = ?, last_test_code = ?
		WHERE id = ?`, s.stamp(), okInt, code, id); err != nil {
		return fmt.Errorf("recording external source test: %w", err)
	}
	return nil
}

// CopyOf returns the sealed copy of ref, or "" when none was made. Copies live in this table, not
// in the vault, so `${secret:NAME}` can never name one and the vault list never shows one.
func (s *SourceStore) CopyOf(ctx context.Context, sourceID, ref string) (string, error) {
	var sealed string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM secret_source_copies WHERE source_id = ? AND ref = ? LIMIT 1`,
		sourceID, ref).Scan(&sealed)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("loading external copy: %w", err)
	}
	return sealed, nil
}

// PutCopy stores or replaces the sealed copy of ref. It is an upsert, so two deploys making the
// first copy at once both succeed and the later write wins.
func (s *SourceStore) PutCopy(ctx context.Context, sourceID, ref, sealed string) error {
	if _, err := s.db.ExecContext(ctx, `INSERT INTO secret_source_copies (source_id, ref, value, synced_at)
		VALUES (?, ?, ?, ?) ON CONFLICT(source_id, ref) DO UPDATE SET value = excluded.value, synced_at = excluded.synced_at`,
		sourceID, ref, sealed, s.stamp()); err != nil {
		return fmt.Errorf("storing external copy: %w", err)
	}
	return nil
}

// Approved reports whether ref was approved for res in res's environment; the same type and id in
// another environment is another resource.
func (s *SourceStore) Approved(ctx context.Context, sourceID, ref string, res coresecrets.ExternalResource) (bool, error) {
	var one int
	err := s.db.QueryRowContext(ctx, `SELECT 1 FROM secret_source_approvals
		WHERE source_id = ? AND ref = ? AND resource_type = ? AND resource_id = ? AND environment_id = ? LIMIT 1`,
		sourceID, ref, res.Type, res.ID, res.EnvironmentID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("checking an external approval: %w", err)
	}
	return true, nil
}

// PutApproval records that approver approved ref for res; approving again refreshes the row.
func (s *SourceStore) PutApproval(ctx context.Context, sourceID, ref string, res coresecrets.ExternalResource, approver string) error {
	if _, err := s.db.ExecContext(ctx, `INSERT INTO secret_source_approvals
		(source_id, ref, resource_type, resource_id, environment_id, approved_by, approved_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(source_id, ref, resource_type, resource_id, environment_id)
		DO UPDATE SET approved_by = excluded.approved_by, approved_at = excluded.approved_at`,
		sourceID, ref, res.Type, res.ID, res.EnvironmentID, approver, s.stamp()); err != nil {
		return fmt.Errorf("recording an external approval: %w", err)
	}
	return s.ClearOrphan(ctx, ref, res)
}

// ClearOrphan drops the record that res referenced ref after its source was removed: the reference
// was approved again, or its resource let it go.
func (s *SourceStore) ClearOrphan(ctx context.Context, ref string, res coresecrets.ExternalResource) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM secret_source_orphans
		WHERE ref = ? AND resource_type = ? AND resource_id = ? AND environment_id = ?`,
		ref, res.Type, res.ID, res.EnvironmentID); err != nil {
		return fmt.Errorf("clearing a removed-source reference: %w", err)
	}
	return nil
}

// RebindApprovals moves a resource's approvals from fromID to toID. A row already present under
// toID wins, so moving twice onto the same id cannot fail on the primary key.
func (s *SourceStore) RebindApprovals(ctx context.Context, resourceType, fromID, toID string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("rebinding external approvals: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // a no-op after Commit
	if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO secret_source_approvals
		(source_id, ref, resource_type, resource_id, environment_id, approved_by, approved_at)
		SELECT source_id, ref, resource_type, ?, environment_id, approved_by, approved_at
		FROM secret_source_approvals WHERE resource_type = ? AND resource_id = ?`,
		toID, resourceType, fromID); err != nil {
		return fmt.Errorf("rebinding external approvals: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM secret_source_approvals WHERE resource_type = ? AND resource_id = ?`,
		resourceType, fromID); err != nil {
		return fmt.Errorf("rebinding external approvals: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE OR IGNORE secret_source_orphans SET resource_id = ? WHERE resource_type = ? AND resource_id = ?`,
		toID, resourceType, fromID); err != nil {
		return fmt.Errorf("rebinding removed-source references: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM secret_source_orphans WHERE resource_type = ? AND resource_id = ?`,
		resourceType, fromID); err != nil {
		return fmt.Errorf("rebinding removed-source references: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("rebinding external approvals: %w", err)
	}
	return nil
}

// RevokeApproval drops one reference's approval for res, in res's environment.
func (s *SourceStore) RevokeApproval(ctx context.Context, sourceID, ref string, res coresecrets.ExternalResource) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM secret_source_approvals
		WHERE source_id = ? AND ref = ? AND resource_type = ? AND resource_id = ? AND environment_id = ?`,
		sourceID, ref, res.Type, res.ID, res.EnvironmentID); err != nil {
		return fmt.Errorf("revoking an external approval: %w", err)
	}
	return nil
}

// ForgetApprovals drops every approval a resource holds, in every environment.
func (s *SourceStore) ForgetApprovals(ctx context.Context, resourceType, resourceID string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM secret_source_approvals WHERE resource_type = ? AND resource_id = ?`,
		resourceType, resourceID); err != nil {
		return fmt.Errorf("forgetting external approvals: %w", err)
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM secret_source_orphans WHERE resource_type = ? AND resource_id = ?`,
		resourceType, resourceID); err != nil {
		return fmt.Errorf("forgetting removed-source references: %w", err)
	}
	return nil
}

func isUniqueErr(err error) bool {
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "unique") || strings.Contains(msg, "duplicate")
}
