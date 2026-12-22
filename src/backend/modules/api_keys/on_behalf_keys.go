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

	"github.com/rs/xid"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

// permApprovalsDecide is the approvals module's decide key. An admin who may not decide approvals
// must not hand out a credential that does.
const permApprovalsDecide rbac.Permission = "approvals.decide"

// onBehalfScopes is the closed set of permissions an on-behalf key may carry: reading the pending
// approvals and deciding one for a named person, which is what an integration such as Home
// Assistant does. They are the approvals module's keys, spelled here because this module may not
// import that one; a key with anything else, or with any role, is never vouched for.
var onBehalfScopes = map[string]bool{
	"approvals.view":   true,
	"approvals.decide": true,
}

// Errors of the on-behalf key flag and of minting such a key.
var (
	ErrOnBehalfWorkloadPrincipal = errors.New("a workload identity principal cannot hold on-behalf keys")
	ErrOnBehalfGrantNotAllowed   = errors.New("an on-behalf key carries only approvals.view and approvals.decide, and no role")
	ErrOnBehalfNotFlagged        = errors.New("the service principal is not allowed on-behalf keys")
)

// OnBehalfStatus is what the service principal page shows: whether the principal may hold
// on-behalf keys, and whether it could be allowed at all (a workload principal never can).
type OnBehalfStatus struct {
	Enabled   bool     `json:"enabled"`
	Eligible  bool     `json:"eligible"`
	EnabledBy string   `json:"enabledBy"`
	EnabledAt *string  `json:"enabledAt"`
	Scopes    []string `json:"scopes"`
}

// OnBehalfStatusOf reads the flag of a service principal.
func (s *Service) OnBehalfStatusOf(ctx context.Context, principalID string) (*OnBehalfStatus, error) {
	workload, err := s.IsWorkloadPrincipal(ctx, principalID)
	if err != nil {
		return nil, err
	}
	st := &OnBehalfStatus{Eligible: !workload, Scopes: []string{"approvals.decide", "approvals.view"}}
	var by, at string
	err = s.db.QueryRowContext(ctx, `SELECT enabled_by, created_at FROM api_key_on_behalf_principals WHERE id = ?`, principalID).Scan(&by, &at)
	if errors.Is(err, sql.ErrNoRows) {
		return st, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading on-behalf flag: %w", err)
	}
	st.Enabled, st.EnabledBy, st.EnabledAt = true, by, &at
	return st, nil
}

// EnableOnBehalf flags a service principal for on-behalf keys. A workload principal is refused:
// its grant is a trust policy's and its keys come only from CI tokens. Each enable writes a new
// grant id, so no key from before it, or from an earlier grant, is vouched for. Twice is a no-op.
func (s *Service) EnableOnBehalf(ctx context.Context, principalID, actorID string) (changed bool, err error) {
	workload, err := s.IsWorkloadPrincipal(ctx, principalID)
	if err != nil {
		return false, err
	}
	if workload {
		return false, ErrOnBehalfWorkloadPrincipal
	}
	now := time.Now().UTC().Format(time.RFC3339)
	err = inTx(ctx, s.db, func(tx *sql.Tx) error {
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM api_key_on_behalf_principals WHERE id = ?`, principalID).Scan(&n); err != nil {
			return fmt.Errorf("reading on-behalf flag: %w", err)
		}
		if n > 0 {
			return nil
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO api_key_on_behalf_principals (id, grant_id, enabled_by, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`,
			principalID, xid.New().String(), actorID, now, now); err != nil {
			return fmt.Errorf("setting on-behalf flag: %w", err)
		}
		changed = true
		return nil
	})
	return changed, err
}

// DisableOnBehalf clears the flag and revokes every key the principal holds that a trust policy
// did not mint. The vouch already refuses them the moment the flag is gone; revoking keeps the
// stored state honest. It returns the revoked key ids.
func (s *Service) DisableOnBehalf(ctx context.Context, principalID string) ([]string, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	var revoked []string
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM api_key_on_behalf_principals WHERE id = ?`, principalID); err != nil {
			return fmt.Errorf("clearing on-behalf flag: %w", err)
		}
		var err error
		// No LIMIT: one principal's hand-made keys, and the audit row must count every one revoked.
		revoked, err = txIDs(ctx, tx,
			`SELECT id FROM api_keys WHERE user_id = ? AND is_active = 1 AND workload_policy_id IS NULL`, principalID)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE api_keys SET is_active = 0, updated_at = ? WHERE user_id = ? AND is_active = 1 AND workload_policy_id IS NULL`,
			now, principalID); err != nil {
			return fmt.Errorf("revoking on-behalf keys: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.invalidate(revoked)
	return revoked, nil
}

// CreateOnBehalf mints a key bound to the principal's current grant and records who minted it. The
// flag is read in the inserting transaction; should a clear still race it, the key names a grant
// that no longer exists and never authenticates. The caller must have validated the grants first.
func (s *Service) CreateOnBehalf(ctx context.Context, principalID, minterID string, in *CreateAPIKeyInput) (*CreateAPIKeyResult, error) {
	return s.createKey(ctx, principalID, in, func(tx *sql.Tx, row *keyRow) error {
		var grant string
		err := tx.QueryRowContext(ctx, `SELECT grant_id FROM api_key_on_behalf_principals WHERE id = ?`, principalID).Scan(&grant)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && grant == "") {
			return ErrOnBehalfNotFlagged
		}
		if err != nil {
			return fmt.Errorf("reading on-behalf grant: %w", err)
		}
		row.onBehalfGrantID, row.mintedBy = grant, minterID
		return nil
	})
}

// IssuersOf implements the VouchedKeyIssuers contract.
func (s *Service) IssuersOf(ctx context.Context, keyID string) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, admissionQueryTimeout)
	defer cancel()
	var ids [4]string
	err := s.db.QueryRowContext(ctx,
		`SELECT COALESCE(ak.minted_by, ''), COALESCE(f.enabled_by, ''), COALESCE(p.created_by, ''), COALESCE(p.updated_by, '')
		   FROM api_keys ak
		   LEFT JOIN api_key_on_behalf_principals f ON f.id = ak.user_id
		   LEFT JOIN api_key_trust_policies p ON p.id = ak.workload_policy_id
		  WHERE ak.id = ?`, keyID).Scan(&ids[0], &ids[1], &ids[2], &ids[3])
	if err != nil {
		return nil, fmt.Errorf("reading api key issuers: %w", err)
	}
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if id != "" {
			out = append(out, id)
		}
	}
	return dedupe(out), nil
}

// ValidateOnBehalfGrants checks a key requested for a flagged principal: no role, at least one
// scope, every scope on the allow-list. The principal must also hold each scope, which the caller
// checks with ValidateGrants against the principal.
func ValidateOnBehalfGrants(in *CreateAPIKeyInput) error {
	if len(in.RoleIDs) > 0 || len(in.Scopes) == 0 {
		return ErrOnBehalfGrantNotAllowed
	}
	for _, scope := range in.Scopes {
		if !onBehalfScopes[strings.TrimSpace(scope)] {
			return ErrOnBehalfGrantNotAllowed
		}
	}
	return nil
}

// VouchServicePrincipalKey is the module's one rbac workload check. It vouches for a key a trust
// policy minted, and for an on-behalf key: a non-ephemeral key of a flagged, non-workload service
// principal, minted under the principal's current grant, that carries no role and only allow-listed
// scopes. The scopes are re-read on every request, so a key later widened by an edit stops authenticating rather than gaining access.
func (s *Service) VouchServicePrincipalKey(ctx context.Context, keyID, ownerID string) (bool, error) {
	if ok, err := s.IsWorkloadKey(ctx, keyID, ownerID); err != nil || ok {
		return ok, err
	}
	ctx, cancel := context.WithTimeout(ctx, admissionQueryTimeout)
	defer cancel()
	var scopes string
	var roles int
	err := s.db.QueryRowContext(ctx,
		`SELECT ak.scopes, (SELECT COUNT(*) FROM api_key_roles r WHERE r.api_key_id = ak.id)
		   FROM api_keys ak
		  INNER JOIN api_key_on_behalf_principals f ON f.id = ak.user_id
		         AND f.grant_id = ak.on_behalf_grant_id AND f.grant_id <> ''
		  INNER JOIN users u ON u.id = ak.user_id
		  WHERE ak.id = ? AND ak.user_id = ? AND ak.ephemeral = 0 AND ak.workload_policy_id IS NULL
		    AND COALESCE(u.auth_provider, '') <> ?`,
		keyID, ownerID, auth.AuthProviderWorkload).Scan(&scopes, &roles)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("checking on-behalf key: %w", err)
	}
	list := decodeJSON(scopes, []string(nil))
	if roles != 0 || len(list) == 0 {
		return false, nil
	}
	for _, scope := range list {
		if !onBehalfScopes[scope] {
			return false, nil
		}
	}
	return true, nil
}
