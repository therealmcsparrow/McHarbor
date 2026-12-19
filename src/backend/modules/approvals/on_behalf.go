// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package approvals

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Sentinel errors for a decision made on behalf of a user.
var (
	ErrOnBehalfServiceOnly = errors.New("only a service principal may decide on behalf of a user")
	ErrOnBehalfUnknownUser = errors.New("no such user to decide on behalf of")
	ErrOnBehalfNotPerson   = errors.New("a decision can be made on behalf of a person only")
	ErrOnBehalfUnavailable = errors.New("the user is inactive, disabled or locked")
)

// Via names the service principal that carries a decision for a person.
type Via struct {
	ID   string
	Name string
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
