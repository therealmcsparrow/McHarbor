// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package registry

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/rs/xid"

	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/registrytags"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

// Service handles registry CRUD operations against the database.
type Service struct {
	db  *sql.DB
	enc *encryption.Service
	// vault follows password links; built without an authorizer it can read and
	// unlink, and WithAuthorizer adds what Link needs.
	vault *secrets.Service
}

// NewService creates a new registry service.
func NewService(db *sql.DB, enc *encryption.Service) *Service {
	svc := &Service{db: db, enc: enc}
	if db != nil && enc != nil {
		svc.vault = secrets.NewService(db, enc, nil)
	}
	return svc
}

// List returns a paginated list of registries. Passwords are omitted.
func (s *Service) List(ctx context.Context, page, perPage int) ([]Registry, int64, error) {
	var total int64
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM registries").Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("counting registries: %w", err)
	}

	offset := (page - 1) * perPage
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, name, url, username, is_default, created_at, updated_at, password_secret_id
		 FROM registries ORDER BY name ASC LIMIT ? OFFSET ?`,
		perPage, offset,
	)
	if err != nil {
		return nil, 0, fmt.Errorf("listing registries: %w", err)
	}
	defer func() {
		if err := rows.Close(); err != nil {
			slog.Warn("closing registry rows failed", "error", err)
		}
	}()

	var items []Registry
	var pointers []sql.NullString
	for rows.Next() {
		reg, pointer, err := scanRegistry(rows)
		if err != nil {
			return nil, 0, fmt.Errorf("scanning registry row: %w", err)
		}
		items = append(items, reg)
		pointers = append(pointers, pointer)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterating registry rows: %w", err)
	}
	// Released before the link lookups so a single-connection pool cannot stall on them.
	if err := rows.Close(); err != nil {
		slog.Warn("closing registry rows failed", "error", err)
	}

	if items == nil {
		items = []Registry{}
	}
	for i := range items {
		link, err := s.linkView(ctx, items[i].ID, items[i].Name, pointers[i])
		if err != nil {
			return nil, 0, err
		}
		items[i].PasswordLink = link
	}

	return items, total, nil
}

// ByID returns a single registry by ID. Password is omitted.
func (s *Service) ByID(ctx context.Context, id string) (*Registry, error) {
	var reg Registry
	var username, pointer sql.NullString
	var isDefault sql.NullBool

	err := s.db.QueryRowContext(ctx,
		`SELECT id, name, url, username, is_default, created_at, updated_at, password_secret_id
		 FROM registries WHERE id = ?`, id,
	).Scan(&reg.ID, &reg.Name, &reg.URL, &username, &isDefault, &reg.CreatedAt, &reg.UpdatedAt, &pointer)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("getting registry %s: %w", id, err)
	}

	reg.Username = username.String
	reg.IsDefault = isDefault.Bool
	link, err := s.linkView(ctx, reg.ID, reg.Name, pointer)
	if err != nil {
		return nil, err
	}
	reg.PasswordLink = link

	return &reg, nil
}

// Create inserts a new registry. The password is encrypted before storage, or
// linked to a vault secret when PasswordSecretID is set; a failed link removes
// the row again so nothing half-created stays behind.
func (s *Service) Create(ctx context.Context, userID string, input CreateRegistryInput) (*Registry, error) {
	if err := validateCredentialInput(input.Password, input.PasswordSecretID); err != nil {
		return nil, err
	}
	if input.PasswordSecretID != "" {
		if err := s.requireVault(); err != nil {
			return nil, err
		}
	}
	encPassword := ""
	if input.Password != "" {
		encrypted, err := s.enc.Encrypt(input.Password)
		if err != nil {
			return nil, fmt.Errorf("encrypting registry password: %w", err)
		}
		encPassword = encrypted
	}

	id := xid.New().String()
	now := time.Now().UTC().Format(time.RFC3339)

	_, err := s.db.ExecContext(ctx,
		// password_secret_id stays NULL; the start-up adoption pass fills it.
		`INSERT INTO registries (id, name, url, username, password, is_default, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, 0, ?, ?)`,
		id, input.Name, input.URL, input.Username, encPassword, now, now,
	)
	if err != nil {
		return nil, fmt.Errorf("inserting registry: %w", err)
	}

	if input.PasswordSecretID != "" {
		if err := s.vault.Link(ctx, userID, passwordTarget(id, input.Name), input.PasswordSecretID); err != nil {
			if _, delErr := s.db.ExecContext(ctx, "DELETE FROM registries WHERE id = ?", id); delErr != nil {
				slog.Error("removing a registry whose link failed", "id", id, "error", delErr)
			}
			return nil, fmt.Errorf("linking registry password: %w", err)
		}
	}

	return s.ByID(ctx, id)
}

// Update applies partial updates to an existing registry. Returns the
// updated registry or nil if the ID was not found. A password link is applied
// first because it refuses before writing anything; the unlink and the own
// value, which replace a link, are written last so a request that fails earlier
// leaves the link in place. An own value on a linked password never touches the
// user secret. The returned LinkChange says what happened to the link, for the audit trail.
func (s *Service) Update(ctx context.Context, userID, id string, input UpdateRegistryInput) (reg *Registry, change LinkChange, err error) {
	// Verify existence
	var existsName string
	var pointer sql.NullString
	if err := s.db.QueryRowContext(ctx, "SELECT name, password_secret_id FROM registries WHERE id = ?", id).Scan(&existsName, &pointer); errors.Is(err, sql.ErrNoRows) {
		return nil, change, nil
	} else if err != nil {
		return nil, change, fmt.Errorf("checking registry existence: %w", err)
	}
	ownValue := ""
	if input.Password != nil {
		ownValue = *input.Password
	}
	if err := validateCredentialInput(ownValue, input.PasswordSecretID); err != nil {
		return nil, change, err
	}
	if input.PasswordUnlink && (ownValue != "" || input.PasswordSecretID != "") {
		return nil, change, ErrLinkAndValue
	}

	// Only a user secret counts as a link: an adopted system pointer is an own
	// value, so an empty password still clears it as it always did.
	var current *secrets.LinkView
	if s.vault != nil {
		current, err = s.vault.LinkViewOf(ctx, passwordTarget(id, existsName))
		if err != nil {
			return nil, change, fmt.Errorf("reading registry password link: %w", err)
		}
	}
	linked := current != nil
	oldPointer := pointer.String

	if input.PasswordSecretID != "" {
		if err := s.requireVault(); err != nil {
			return nil, change, err
		}
		if err := s.vault.Link(ctx, userID, passwordTarget(id, existsName), input.PasswordSecretID); err != nil {
			return nil, change, fmt.Errorf("linking registry password: %w", err)
		}
		change.LinkedSecretID = input.PasswordSecretID
		// A later step may still fail with the link already committed; the row's id
		// and name come back beside the error so the handler can audit the link.
		defer func() {
			if err != nil && reg == nil {
				reg = &Registry{ID: id, Name: existsName}
			}
		}()
	}

	now := time.Now().UTC().Format(time.RFC3339)

	if input.Name != nil {
		if _, err := s.db.ExecContext(ctx, "UPDATE registries SET name = ?, updated_at = ? WHERE id = ?", *input.Name, now, id); err != nil {
			return nil, change, fmt.Errorf("updating registry name: %w", err)
		}
	}
	if input.URL != nil {
		if _, err := s.db.ExecContext(ctx, "UPDATE registries SET url = ?, updated_at = ? WHERE id = ?", *input.URL, now, id); err != nil {
			return nil, change, fmt.Errorf("updating registry url: %w", err)
		}
	}
	if input.Username != nil {
		if _, err := s.db.ExecContext(ctx, "UPDATE registries SET username = ?, updated_at = ? WHERE id = ?", *input.Username, now, id); err != nil {
			return nil, change, fmt.Errorf("updating registry username: %w", err)
		}
	}
	// An empty password never overwrites a linked field: a form that leaves it
	// untouched must keep the link.
	if input.Password != nil && input.PasswordSecretID == "" && (!linked || ownValue != "") {
		encrypted, err := s.enc.Encrypt(*input.Password)
		if err != nil {
			return nil, change, fmt.Errorf("encrypting registry password: %w", err)
		}
		// Clearing password_secret_id keeps the vault copy from going stale:
		// the read-through falls back to the column just written and the next
		// boot re-adopts it.
		if _, err := s.db.ExecContext(ctx, "UPDATE registries SET password = ?, password_secret_id = NULL, updated_at = ? WHERE id = ?", encrypted, now, id); err != nil {
			return nil, change, fmt.Errorf("updating registry password: %w", err)
		}
		if linked {
			if err := s.vault.DeleteReference(ctx, oldPointer, linkResourceType, id, passwordField); err != nil {
				return nil, change, fmt.Errorf("dropping the replaced password link reference: %w", err)
			}
			change.Unlinked = true
		}
	}
	if input.PasswordUnlink && linked {
		if err := s.vault.Unlink(ctx, passwordTarget(id, existsName)); err != nil {
			return nil, change, fmt.Errorf("unlinking registry password: %w", err)
		}
		change.Unlinked = true
	}
	if input.IsDefault != nil {
		if *input.IsDefault {
			// Clear all other defaults first
			if _, err := s.db.ExecContext(ctx, "UPDATE registries SET is_default = 0, updated_at = ?", now); err != nil {
				return nil, change, fmt.Errorf("clearing default registries: %w", err)
			}
		}
		if _, err := s.db.ExecContext(ctx, "UPDATE registries SET is_default = ?, updated_at = ? WHERE id = ?", *input.IsDefault, now, id); err != nil {
			return nil, change, fmt.Errorf("updating registry default flag: %w", err)
		}
	}

	reg, err = s.ByID(ctx, id)
	return reg, change, err
}

// Delete removes a registry by ID. Its password link reference goes first,
// because it would otherwise keep the linked secret undeletable; a failure
// there leaves the row and its link untouched. Returns true if a row was deleted.
func (s *Service) Delete(ctx context.Context, id string) (bool, error) {
	var pointer sql.NullString
	var name string
	err := s.db.QueryRowContext(ctx, "SELECT name, password_secret_id FROM registries WHERE id = ?", id).Scan(&name, &pointer)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("reading registry %s before delete: %w", id, err)
	}

	if pointer.String != "" && s.vault != nil {
		if err := s.vault.DeleteReference(ctx, pointer.String, linkResourceType, id, passwordField); err != nil {
			return false, fmt.Errorf("removing link reference of registry %s: %w", id, err)
		}
	}
	result, err := s.db.ExecContext(ctx, "DELETE FROM registries WHERE id = ?", id)
	if err != nil {
		return false, fmt.Errorf("deleting registry %s: %w", id, err)
	}

	return db.RowsAffected(result) > 0, nil
}

// ConnectionTestResult holds the outcome of a registry connection test.
type ConnectionTestResult struct {
	Reachable  bool `json:"success"`
	StatusCode int  `json:"statusCode"`
}

// TestConnection checks whether the registry's /v2/ endpoint is reachable.
// Returns nil result with no error when the registry ID is not found; a
// password link whose secret is gone is an error, not a reachable registry.
func (s *Service) TestConnection(ctx context.Context, id string) (*ConnectionTestResult, error) {
	var regURL, name, username, encPassword, pointer sql.NullString
	err := s.db.QueryRowContext(ctx,
		"SELECT url, name, username, password, password_secret_id FROM registries WHERE id = ?", id,
	).Scan(&regURL, &name, &username, &encPassword, &pointer)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("looking up registry %s for connection test: %w", id, err)
	}
	if _, err := s.readPassword(ctx, id, name.String, pointer, encPassword.String); err != nil {
		return nil, fmt.Errorf("reading registry %s password for connection test: %w", id, err)
	}

	testURL := regURL.String + "/v2/"
	client := &http.Client{Timeout: 10 * time.Second}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, testURL, nil)
	if err != nil {
		return &ConnectionTestResult{Reachable: false, StatusCode: 0}, nil
	}
	resp, err := client.Do(req)
	if err != nil {
		return &ConnectionTestResult{Reachable: false, StatusCode: 0}, nil
	}
	defer func() {
		if err := resp.Body.Close(); err != nil {
			slog.Debug("closing registry test response body failed", "error", err)
		}
	}()

	// 200 or 401 means the registry is reachable
	reachable := resp.StatusCode == 200 || resp.StatusCode == 401

	return &ConnectionTestResult{
		Reachable:  reachable,
		StatusCode: resp.StatusCode,
	}, nil
}

// scanRegistry scans a row from the registries table (without password) and
// returns the row's password link pointer beside it.
func scanRegistry(rows *sql.Rows) (Registry, sql.NullString, error) {
	var reg Registry
	var username, pointer sql.NullString
	var isDefault sql.NullBool

	if err := rows.Scan(&reg.ID, &reg.Name, &reg.URL, &username, &isDefault,
		&reg.CreatedAt, &reg.UpdatedAt, &pointer); err != nil {
		return Registry{}, sql.NullString{}, err
	}

	reg.Username = username.String
	reg.IsDefault = isDefault.Bool

	return reg, pointer, nil
}

// CredentialsForHost returns the stored username and password of the
// registry whose URL names host, so a tag lookup authenticates the way a pull would.
func (s *Service) CredentialsForHost(ctx context.Context, host string) (string, string, bool, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id, name, url, username, password, password_secret_id FROM registries ORDER BY is_default DESC, name ASC LIMIT 1000")
	if err != nil {
		return "", "", false, fmt.Errorf("listing registries for credentials: %w", err)
	}
	defer func() {
		if err := rows.Close(); err != nil {
			slog.Debug("closing registry rows failed", "error", err)
		}
	}()
	for rows.Next() {
		var id, name string
		var regURL, username, encPassword, pointer sql.NullString
		if err := rows.Scan(&id, &name, &regURL, &username, &encPassword, &pointer); err != nil {
			return "", "", false, fmt.Errorf("scanning registry credentials: %w", err)
		}
		if registrytags.HostKey(regURL.String) != host {
			continue
		}
		password, err := s.readPassword(ctx, id, name, pointer, encPassword.String)
		if err != nil {
			return "", "", false, fmt.Errorf("reading registry password: %w", err)
		}
		return username.String, password, true, nil
	}
	return "", "", false, rows.Err()
}

// CredentialsByID returns the stored username and password of one registry
// row, for a caller that has already checked the acting user and the target host.
func (s *Service) CredentialsByID(ctx context.Context, id string) (string, string, bool, error) {
	var name string
	var username, encPassword, pointer sql.NullString
	err := s.db.QueryRowContext(ctx,
		"SELECT name, username, password, password_secret_id FROM registries WHERE id = ?", id,
	).Scan(&name, &username, &encPassword, &pointer)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", false, nil
	}
	if err != nil {
		return "", "", false, fmt.Errorf("reading registry %s credentials: %w", id, err)
	}
	password, err := s.readPassword(ctx, id, name, pointer, encPassword.String)
	if err != nil {
		return "", "", false, fmt.Errorf("reading registry password: %w", err)
	}
	return username.String, password, true, nil
}
