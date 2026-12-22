// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package apikeys

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/rs/xid"

	"github.com/therealmcsparrow/mcharbor/core/db"
)

// Exchange lifetimes, in minutes, and how long an expired exchanged key is kept.
const (
	DefaultExchangeTTLMinutes = 15
	MaxExchangeTTLMinutes     = 60
	EphemeralRetention        = 24 * time.Hour
	maxKeyNameRunes           = 200
	// MaxLiveChildren caps the unexpired keys one parent may have at a time, so a leaked
	// parent cannot mint an unbounded number of live credentials. A CI job needs one.
	MaxLiveChildren = 50
)

// Sentinel errors of the exchange path; the handler maps each to an i18n code.
var (
	ErrExchangeNotAllowed    = errors.New("only an active, non-exchanged key can exchange")
	ErrExchangeTTL           = errors.New("exchanged key lifetime must be 1 to 60 minutes")
	ErrExchangeExceedsParent = errors.New("exchanged key grant exceeds the calling key")
	ErrEphemeralImmutable    = errors.New("an exchanged key cannot be edited")
	ErrExchangeTooMany       = errors.New("the calling key already has the maximum number of live exchanged keys")
)

// Exchange mints a short-lived child of the key parentID. The child's roles, scopes,
// environment fence and IP allow-list are each a subset of the parent's, its expiry never
// passes the parent's, and it can never exchange in turn. The plaintext is returned once.
func (s *Service) Exchange(ctx context.Context, parentID string, in *ExchangeAPIKeyInput, now time.Time) (*CreateAPIKeyResult, error) {
	ttl := in.TTLMinutes
	if ttl == 0 {
		ttl = DefaultExchangeTTLMinutes
	}
	if ttl < 1 || ttl > MaxExchangeTTLMinutes {
		return nil, ErrExchangeTTL
	}
	parent, err := s.Get(ctx, parentID)
	if err != nil {
		return nil, err
	}
	if parent == nil || !parent.IsActive || parent.Ephemeral || parent.ParentID != nil {
		return nil, ErrExchangeNotAllowed
	}
	expires := now.Add(time.Duration(ttl) * time.Minute)
	if parent.ExpiresAt != nil && *parent.ExpiresAt != "" {
		parentExpiry, err := time.Parse(time.RFC3339, *parent.ExpiresAt)
		if err != nil || !parentExpiry.After(now) {
			return nil, ErrExchangeNotAllowed
		}
		if parentExpiry.Before(expires) {
			expires = parentExpiry
		}
	}

	roleIDs, scopes, err := s.childGrants(ctx, parent, in)
	if err != nil {
		return nil, err
	}
	envIDs, err := s.childEnvironments(ctx, parent, in.EnvironmentIDs)
	if err != nil {
		return nil, err
	}
	cidrs, err := s.childAllowList(ctx, parent.ID, in.AllowedCIDRs)
	if err != nil {
		return nil, err
	}

	plain, hash, display, err := newKeyMaterial()
	if err != nil {
		return nil, err
	}
	id := xid.New().String()
	stamp := now.UTC().Format(time.RFC3339)
	expiresAt := expires.UTC().Format(time.RFC3339)
	row := keyRow{
		id: id, userID: parent.UserID, name: childName(in.Name, parent.Name), hash: hash, display: display,
		scopes: scopes, cidrs: cidrs, expiresAt: &expiresAt, parentID: parent.ID, ephemeral: true, now: stamp,
	}
	// A child of a signed key is signed too, with a secret of its own returned once here, so a
	// child handed to a less trusted job never holds the parent's secret.
	var signingSecret string
	if parent.RequireSignedRequests {
		if signingSecret, row.sealedSecret, err = s.mintSigningSecret(); err != nil {
			return nil, err
		}
		row.requireSigned = true
	}
	err = inTx(ctx, s.db, func(tx *sql.Tx) error {
		if err := capLiveChildren(ctx, tx, parent.ID, stamp); err != nil {
			return err
		}
		if err := insertKeyRow(ctx, tx, &row); err != nil {
			return err
		}
		if err := replaceRoles(ctx, tx, id, roleIDs, stamp); err != nil {
			return err
		}
		return replaceEnvironments(ctx, tx, id, envIDs, stamp)
	})
	if err != nil {
		return nil, err
	}
	result, err := s.resultFor(ctx, id, plain)
	if err != nil {
		return nil, err
	}
	result.SigningSecret = signingSecret
	return result, nil
}

// capLiveChildren enforces MaxLiveChildren inside the transaction that inserts the child. It first
// writes the parent's row, which takes that row's write lock on every dialect and holds it until
// commit, so concurrent exchanges of one parent run the count one after another and the 51st finds
// the 50 before it. A parent deleted or deactivated meanwhile refuses the exchange.
func capLiveChildren(ctx context.Context, tx *sql.Tx, parentID, now string) error {
	locked, err := tx.ExecContext(ctx, `UPDATE api_keys SET updated_at = ? WHERE id = ? AND is_active = 1`, now, parentID)
	if err != nil {
		return fmt.Errorf("locking the calling key: %w", err)
	}
	if db.RowsAffected(locked) == 0 {
		return ErrExchangeNotAllowed
	}
	var live int
	if err := tx.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM api_keys WHERE parent_id = ? AND is_active = 1 AND expires_at > ?`,
		parentID, now).Scan(&live); err != nil {
		return fmt.Errorf("counting live exchanged keys: %w", err)
	}
	if live >= MaxLiveChildren {
		return ErrExchangeTooMany
	}
	return nil
}

// childGrants resolves the child's roles and scopes. Leaving both out inherits both; naming
// either replaces both, so asking for one scope really narrows to that scope.
func (s *Service) childGrants(ctx context.Context, parent *APIKey, in *ExchangeAPIKeyInput) ([]string, []string, error) {
	parentRoles := make([]string, 0, len(parent.Roles))
	for _, r := range parent.Roles {
		parentRoles = append(parentRoles, r.ID)
	}
	if in.RoleIDs == nil && in.Scopes == nil {
		return parentRoles, nonNil(parent.Scopes), nil
	}
	roleIDs, scopes := dedupe(in.RoleIDs), dedupe(in.Scopes)
	if len(roleIDs) == 0 && len(scopes) == 0 {
		return nil, nil, ErrGrantsRequired
	}
	onParent := make(map[string]bool, len(parentRoles))
	for _, id := range parentRoles {
		onParent[id] = true
	}
	for _, id := range roleIDs {
		if !onParent[id] {
			return nil, nil, ErrExchangeExceedsParent
		}
	}
	if len(scopes) == 0 {
		return roleIDs, scopes, nil
	}

	held := make(map[string]bool)
	for _, p := range parent.Scopes {
		held[p] = true
	}
	rolePerms, err := s.rolePermissions(ctx, parentRoles)
	if err != nil {
		return nil, nil, err
	}
	for _, p := range rolePerms {
		held[p] = true
	}
	for _, scope := range scopes {
		if !held["*"] && !held[scope] {
			return nil, nil, ErrExchangeExceedsParent
		}
	}
	return roleIDs, scopes, nil
}

// rolePermissions returns the union of the permission keys the given roles carry.
func (s *Service) rolePermissions(ctx context.Context, roleIDs []string) ([]string, error) {
	if len(roleIDs) == 0 {
		return nil, nil
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT permissions FROM roles WHERE id IN (`+placeholders(len(roleIDs))+`) LIMIT 1000`, // SQL identifier: placeholders() emits only "?" markers
		anyArgs(roleIDs)...)
	if err != nil {
		return nil, fmt.Errorf("querying parent roles: %w", err)
	}
	defer func() { logCloseErr(rows.Close()) }()
	var out []string
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return nil, fmt.Errorf("scanning parent role: %w", err)
		}
		out = append(out, decodeJSON[[]string](raw, nil)...)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating parent roles: %w", err)
	}
	return out, nil
}

// childEnvironments applies the fence rule: a fenced parent's child must be fenced to a
// subset of it; an unfenced parent's child may name any existing environment, or none.
func (s *Service) childEnvironments(ctx context.Context, parent *APIKey, requested []string) ([]string, error) {
	if requested == nil {
		return nonNil(parent.EnvironmentIDs), nil
	}
	envIDs := dedupe(requested)
	if len(parent.EnvironmentIDs) > 0 {
		fence := make(map[string]bool, len(parent.EnvironmentIDs))
		for _, id := range parent.EnvironmentIDs {
			fence[id] = true
		}
		if len(envIDs) == 0 {
			return nil, ErrExchangeExceedsParent
		}
		for _, id := range envIDs {
			if !fence[id] {
				return nil, ErrExchangeExceedsParent
			}
		}
		return envIDs, nil
	}
	if len(envIDs) > 0 {
		var found int
		if err := s.db.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM environments WHERE id IN (`+placeholders(len(envIDs))+`)`, // SQL identifier: placeholders() emits only "?" markers
			anyArgs(envIDs)...).Scan(&found); err != nil {
			return nil, fmt.Errorf("querying requested environments: %w", err)
		}
		if found != len(envIDs) {
			return nil, ErrGrantInvalid
		}
	}
	return envIDs, nil
}

// childAllowList reads the parent's stored list (a corrupt one fails the exchange) and
// returns the child's: the parent's when none was asked for, otherwise a list inside it.
func (s *Service) childAllowList(ctx context.Context, parentID string, requested []string) ([]string, error) {
	var raw string
	if err := s.db.QueryRowContext(ctx, `SELECT allowed_cidrs FROM api_keys WHERE id = ?`, parentID).Scan(&raw); err != nil {
		return nil, fmt.Errorf("reading parent allow-list: %w", err)
	}
	parentList, err := ParseAllowList(raw)
	if err != nil {
		return nil, err
	}
	if requested == nil {
		return parentList.Strings(), nil
	}
	cidrs, err := NormalizeCIDRs(requested)
	if err != nil {
		return nil, err
	}
	childList := AllowList{}
	for _, c := range cidrs {
		p, err := parseEntry(c)
		if err != nil {
			return nil, fmt.Errorf("%w: %q", ErrCIDRInvalid, c)
		}
		childList.prefixes = append(childList.prefixes, p)
	}
	if !childList.Within(parentList) {
		return nil, ErrExchangeExceedsParent
	}
	return cidrs, nil
}

// childName is the requested name, or the parent's with a suffix, capped in length.
func childName(requested, parentName string) string {
	name := strings.TrimSpace(requested)
	if name == "" {
		name = parentName + " (exchanged)"
	}
	if utf8.RuneCountInString(name) > maxKeyNameRunes {
		name = string([]rune(name)[:maxKeyNameRunes])
	}
	return name
}

// PurgeEphemeral deletes exchanged keys that expired more than EphemeralRetention ago, with
// their usage events and the tombstones the delete trigger writes: a CI pipeline mints keys
// by the hundred, and keeping each as a tombstone would bury the real keys in the list.
// One call handles at most 1000 keys; the hourly tick takes the rest.
func (s *Service) PurgeEphemeral(ctx context.Context, now time.Time) (int64, error) {
	cutoff := now.Add(-EphemeralRetention).UTC().Format(time.RFC3339)
	var deleted int64
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		ids, err := expiredEphemeralIDs(ctx, tx, cutoff)
		if err != nil || len(ids) == 0 {
			return err
		}
		in := placeholders(len(ids))
		args := anyArgs(ids)
		if _, err := tx.ExecContext(ctx, `DELETE FROM api_key_usage_events WHERE api_key_id IN (`+in+`)`, args...); err != nil { // SQL identifier: placeholders() emits only "?" markers
			return fmt.Errorf("deleting exchanged key usage: %w", err)
		}
		res, err := tx.ExecContext(ctx, `DELETE FROM api_keys WHERE id IN (`+in+`)`, args...) // SQL identifier: placeholders() emits only "?" markers
		if err != nil {
			return fmt.Errorf("deleting expired exchanged keys: %w", err)
		}
		deleted = db.RowsAffected(res)
		if _, err := tx.ExecContext(ctx, `DELETE FROM api_key_tombstones WHERE id IN (`+in+`)`, args...); err != nil { // SQL identifier: placeholders() emits only "?" markers
			return fmt.Errorf("deleting exchanged key tombstones: %w", err)
		}
		return nil
	})
	return deleted, err
}

// expiredEphemeralIDs lists up to 1000 exchanged keys that expired before cutoff.
func expiredEphemeralIDs(ctx context.Context, tx *sql.Tx, cutoff string) ([]string, error) {
	rows, err := tx.QueryContext(ctx,
		`SELECT id FROM api_keys WHERE ephemeral = 1 AND expires_at IS NOT NULL AND expires_at < ? LIMIT 1000`, cutoff)
	if err != nil {
		return nil, fmt.Errorf("listing expired exchanged keys: %w", err)
	}
	defer func() { logCloseErr(rows.Close()) }()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scanning expired exchanged key: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating expired exchanged keys: %w", err)
	}
	return ids, nil
}
