// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package apikeys

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/apikeyusage"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// admissionName is the registry name of this module's Bearer check.
const admissionName = "api_keys.allow_list_and_parent"

// admissionQueryTimeout bounds the one extra read every Bearer request pays.
const admissionQueryTimeout = 5 * time.Second

// Admission returns the check the Bearer middleware runs after its expiry test: an exchanged
// key whose parent is revoked, expired or gone is refused as such, and a key used from an
// address outside its own (or its parent's) allow-list is refused with ip_denied.
// clientIP must be the trusted-proxy-aware resolution of the request's origin.
func (s *Service) Admission(clientIP func(*http.Request) string) rbac.APIKeyAdmission {
	return func(r *http.Request, keyID string) (*rbac.APIKeyDenial, error) {
		ctx, cancel := context.WithTimeout(r.Context(), admissionQueryTimeout)
		defer cancel()
		var (
			ownRaw                       string
			parentID, foundID, parentRaw sql.NullString
			parentExpires                sql.NullString
			parentActive                 sql.NullBool
			workloadPolicy, policyFound  sql.NullString
			policyEnabled                sql.NullInt64
		)
		err := s.db.QueryRowContext(ctx,
			`SELECT ak.allowed_cidrs, ak.parent_id, p.id, p.is_active, p.expires_at, p.allowed_cidrs,
			        ak.workload_policy_id, wp.id, wp.enabled
			   FROM api_keys ak LEFT JOIN api_keys p ON p.id = ak.parent_id
			   LEFT JOIN api_key_trust_policies wp ON wp.id = ak.workload_policy_id
			  WHERE ak.id = ?`, keyID).Scan(&ownRaw, &parentID, &foundID, &parentActive, &parentExpires, &parentRaw,
			&workloadPolicy, &policyFound, &policyEnabled)
		if errors.Is(err, sql.ErrNoRows) {
			return revokedDenial(), nil
		}
		if err != nil {
			return nil, fmt.Errorf("reading api key admission state: %w", err)
		}
		// A key a trust policy minted dies with the policy: deleted or disabled, its keys stop at once.
		if workloadPolicy.Valid && workloadPolicy.String != "" && (!policyFound.Valid || policyEnabled.Int64 != 1) {
			return revokedDenial(), nil
		}

		lists := make([]AllowList, 0, 2)
		own, err := ParseAllowList(ownRaw)
		if err != nil {
			return nil, err
		}
		lists = append(lists, own)

		if parentID.Valid && parentID.String != "" {
			if !foundID.Valid || !parentActive.Valid || !parentActive.Bool {
				return revokedDenial(), nil
			}
			if parentExpires.Valid && parentExpires.String != "" {
				expires, perr := time.Parse(time.RFC3339, parentExpires.String)
				if perr != nil || time.Now().UTC().After(expires) {
					return &rbac.APIKeyDenial{Status: http.StatusUnauthorized, Code: i18n.ErrAPIKeyExpired, Outcome: apikeyusage.OutcomeExpired}, nil
				}
			}
			parentList, err := ParseAllowList(parentRaw.String)
			if err != nil {
				return nil, err
			}
			lists = append(lists, parentList)
		}

		var ip string
		resolved := false
		for _, l := range lists {
			if l.Empty() {
				continue
			}
			if !resolved {
				ip, resolved = clientIP(r), true
			}
			if !l.Allows(ip) {
				slog.Warn("api key refused: client address outside its ip allow-list", "keyID", keyID)
				return &rbac.APIKeyDenial{Status: http.StatusForbidden, Code: ErrAPIKeyIPDenied, Outcome: apikeyusage.OutcomeIPDenied}, nil
			}
		}
		return nil, nil
	}
}

// revokedDenial is the refusal of a key whose parent (or own row) is gone or switched off.
func revokedDenial() *rbac.APIKeyDenial {
	return &rbac.APIKeyDenial{Status: http.StatusUnauthorized, Code: i18n.ErrAPIKeyRevoked, Outcome: apikeyusage.OutcomeRevoked}
}

// clientIPFor resolves the request origin through the host's trusted-proxy resolver, read at
// request time; with no resolver wired it is the socket peer, never a forwarding header.
func clientIPFor(app *router.AppDeps) func(*http.Request) string {
	return func(r *http.Request) string {
		if ip := app.ClientKey(r); ip != "" {
			return ip
		}
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			return r.RemoteAddr
		}
		return host
	}
}
