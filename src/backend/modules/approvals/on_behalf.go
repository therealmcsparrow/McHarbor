// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package approvals

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

// Sentinel errors for a decision made on behalf of a user.
var (
	ErrOnBehalfServiceOnly = errors.New("only a service principal may decide on behalf of a user")
	ErrOnBehalfUnknownUser = errors.New("no such user to decide on behalf of")
	ErrOnBehalfNotPerson   = errors.New("a decision can be made on behalf of a person only")
	ErrOnBehalfUnavailable = errors.New("the user is inactive, disabled or locked")
	ErrOnBehalfIssuer      = errors.New("the requester issued the key that carries this decision")
	ErrAccountVoteLimit    = errors.New("the service principal already carried an approval on this request")

	errNoIssuerLookup = errors.New("api key issuers cannot be read")
)

// Via names the service principal that carries a decision for a person, and the people who issued
// the API key it came with; none of them may have a request of their own decided through it.
type Via struct {
	ID      string
	Name    string
	Issuers []string
}

// Person is the user a service principal decides for.
type Person struct {
	ID       string
	Username string
}

// ResolvePerson finds the user named by a McHarbor username (case-insensitive, as sign-in is) and
// refuses one who must not act: another service principal, an inactive or disabled account, or one
// locked after failed sign-ins. A lock whose time has passed no longer counts, and an unreadable
// lock value is treated as a lock, because this check guards an authorization decision.
func (s *Service) ResolvePerson(ctx context.Context, username string) (*Person, error) {
	name := strings.ToLower(strings.TrimSpace(username))
	if name == "" {
		return nil, ErrOnBehalfUnknownUser
	}
	var p Person
	var active bool
	var disabledAt, lockedUntil, kind string
	err := s.db.QueryRowContext(ctx, `SELECT id, username, is_active, COALESCE(disabled_at, ''),
		COALESCE(password_locked_until, ''), COALESCE(principal_kind, 'user') FROM users WHERE username = ?`, name).
		Scan(&p.ID, &p.Username, &active, &disabledAt, &lockedUntil, &kind)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrOnBehalfUnknownUser
	}
	if err != nil {
		return nil, fmt.Errorf("resolving on-behalf user: %w", err)
	}
	if kind != "user" {
		return nil, ErrOnBehalfNotPerson
	}
	if !active || disabledAt != "" {
		return nil, ErrOnBehalfUnavailable
	}
	if lockedUntil != "" {
		until, err := time.Parse(time.RFC3339, lockedUntil)
		if err != nil || s.now().Before(until) {
			return nil, ErrOnBehalfUnavailable
		}
	}
	return &p, nil
}

// issued reports whether userID issued the key that carries the decision.
func (v *Via) issued(userID string) bool {
	return v != nil && slices.Contains(v.Issuers, userID)
}

// keyIssuers names who issued the API key r came with; a request without a key has none. With no
// lookup wired it is an error, so a missing provider refuses the vote instead of skipping the check.
func (h *Handler) keyIssuers(r *http.Request) ([]string, error) {
	key := rbac.APIKeyFromContext(r.Context())
	if key == nil {
		return nil, nil
	}
	if h.issuers == nil {
		return nil, errNoIssuerLookup
	}
	return h.issuers.IssuersOf(r.Context(), key.KeyID)
}

// keyFence is the environment list the calling API key is limited to; empty means no limit.
func keyFence(r *http.Request) []string {
	if key := rbac.APIKeyFromContext(r.Context()); key != nil {
		return key.EnvironmentIDs
	}
	return nil
}

// insideFence reports whether a key limited to fence may see req. A request that names no
// environment is visible, as rbac lets such a key act on it.
func insideFence(req *Request, fence []string) bool {
	return len(fence) == 0 || req.EnvironmentID == nil || *req.EnvironmentID == "" || slices.Contains(fence, *req.EnvironmentID)
}
