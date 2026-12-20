// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package users

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/useragent"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

// SettingSignInHistoryDays is the settings key holding how many days of sign-in history are
// kept; modules/settings range-checks writes to it under the same name.
const SettingSignInHistoryDays = "security.signin_history_days"

const (
	// DefaultSignInHistoryDays applies while no setting row exists.
	DefaultSignInHistoryDays = 90
	// MinSignInHistoryDays keeps a week, so a typo cannot erase the trail an incident needs.
	MinSignInHistoryDays = 7
	// MaxSignInHistoryDays is a year; personal data is not kept longer than its purpose needs.
	MaxSignInHistoryDays = 365
)

// signInPruneBatch bounds one DELETE, so the write lock is held for milliseconds at a time.
const signInPruneBatch = 500

// knownSignInReasons are the failure reasons the sign-in paths write; anything else is
// reported as "other" so the UI always has a translation key for it.
var knownSignInReasons = map[string]struct{}{
	"invalid_credentials": {}, "disabled": {}, "locked": {}, "ip_locked": {},
	"service_principal": {}, "not_provisioned": {}, "directory_unavailable": {},
}

// SignInView is one row of a user's sign-in history. Reason is empty for a success and a
// failure code otherwise; the frontend translates it.
type SignInView struct {
	ID        string `json:"id"`
	CreatedAt string `json:"createdAt"`
	IPAddress string `json:"ipAddress"`
	Browser   string `json:"browser"`
	UserAgent string `json:"userAgent"`
	Succeeded bool   `json:"succeeded"`
	Reason    string `json:"reason,omitempty"`
}

// ListSignIns returns one page of userID's sign-in attempts, newest first, and the total.
func (s *Service) ListSignIns(ctx context.Context, userID string, page, perPage int) ([]SignInView, int64, error) {
	var total int64
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM login_attempts WHERE user_id = ?`, userID).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("counting sign-ins for %s: %w", userID, err)
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, created_at, COALESCE(ip_address, ''), COALESCE(user_agent, ''), succeeded, COALESCE(reason, '')
		  FROM login_attempts
		 WHERE user_id = ?
		 ORDER BY created_at DESC, id DESC
		 LIMIT ? OFFSET ?`, userID, perPage, (page-1)*perPage)
	if err != nil {
		return nil, 0, fmt.Errorf("listing sign-ins for %s: %w", userID, err)
	}
	defer func() { closeutil.Report(rows.Close(), "rows") }()

	out := []SignInView{}
	for rows.Next() {
		var v SignInView
		var reason string
		if err := rows.Scan(&v.ID, &v.CreatedAt, &v.IPAddress, &v.UserAgent, &v.Succeeded, &reason); err != nil {
			return nil, 0, fmt.Errorf("scanning sign-in: %w", err)
		}
		v.Browser = useragent.Browser(v.UserAgent)
		if !v.Succeeded {
			v.Reason = signInReason(reason)
		}
		out = append(out, v)
	}
	return out, total, rows.Err()
}

// signInReason maps a stored failure reason onto the closed set the frontend translates.
func signInReason(reason string) string {
	if _, ok := knownSignInReasons[reason]; ok {
		return reason
	}
	return "other"
}

// SignInHistoryDays reads the retention setting, clamped to its bounds; a missing or
// unparseable row means the default, so a bad row can neither erase nor hoard the history.
func (s *Service) SignInHistoryDays(ctx context.Context) int {
	var raw string
	err := s.db.QueryRowContext(ctx, `SELECT COALESCE(value, '') FROM settings WHERE key = ?`, SettingSignInHistoryDays).Scan(&raw)
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			slog.Warn("users: reading sign-in history setting failed", "error", err)
		}
		return DefaultSignInHistoryDays
	}
	days, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		return DefaultSignInHistoryDays
	}
	return ClampSignInHistoryDays(days)
}

// ClampSignInHistoryDays forces days into [MinSignInHistoryDays, MaxSignInHistoryDays].
func ClampSignInHistoryDays(days int) int {
	return min(max(days, MinSignInHistoryDays), MaxSignInHistoryDays)
}

// PruneSignInHistory deletes sign-in attempts older than the configured retention.
func (s *Service) PruneSignInHistory(ctx context.Context) (int64, error) {
	return s.pruneSignInsOlderThan(ctx, s.SignInHistoryDays(ctx), signInPruneBatch)
}

// pruneSignInsOlderThan deletes in batches of batch rows. julianday() on both sides because
// stored values are RFC3339 and SQLite's own datetime layout sorts differently at the boundary.
func (s *Service) pruneSignInsOlderThan(ctx context.Context, days, batch int) (int64, error) {
	var total int64
	for {
		res, err := s.db.ExecContext(ctx, `
			DELETE FROM login_attempts WHERE id IN (
				SELECT id FROM login_attempts
				 WHERE julianday(created_at) < julianday('now', '-' || ? || ' days')
				 LIMIT ?)`, days, batch)
		if err != nil {
			return total, fmt.Errorf("pruning sign-in history: %w", err)
		}
		n := dbRowsAffected(res)
		total += int64(n)
		if n < batch {
			return total, nil
		}
		if err := ctx.Err(); err != nil {
			return total, fmt.Errorf("pruning sign-in history: %w", err)
		}
	}
}

// SignInFeedEntry is one row of the installation-wide sign-in feed: the attempted username with
// the same address, browser and outcome fields a user's own history carries.
type SignInFeedEntry struct {
	Username  string `json:"username"`
	CreatedAt string `json:"createdAt"`
	IPAddress string `json:"ipAddress"`
	Browser   string `json:"browser"`
	Succeeded bool   `json:"succeeded"`
	Reason    string `json:"reason,omitempty"`
}

// ListSignInFeed returns one page of every user's sign-in attempts inside [since, until], newest
// first, and the total. A zero bound is open; the retention setting limits what exists at all.
func (s *Service) ListSignInFeed(ctx context.Context, since, until time.Time, page, perPage int) ([]SignInFeedEntry, int64, error) {
	lo, hi := "", ""
	if !since.IsZero() {
		lo = since.UTC().Format(time.RFC3339)
	}
	if !until.IsZero() {
		hi = until.UTC().Format(time.RFC3339)
	}
	const inWindow = `(? = '' OR julianday(created_at) >= julianday(?)) AND (? = '' OR julianday(created_at) <= julianday(?))`
	var total int64
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM login_attempts WHERE `+inWindow, lo, lo, hi, hi).Scan(&total); err != nil { // SQL identifier: inWindow is a constant
		return nil, 0, fmt.Errorf("counting the sign-in feed: %w", err)
	}
	rows, err := s.db.QueryContext(ctx, `SELECT COALESCE(username, ''), created_at, COALESCE(ip_address, ''), COALESCE(user_agent, ''), succeeded, COALESCE(reason, '') FROM login_attempts WHERE `+inWindow+` ORDER BY created_at DESC, id DESC LIMIT ? OFFSET ?`, lo, lo, hi, hi, perPage, (page-1)*perPage) // SQL identifier: inWindow is a constant
	if err != nil {
		return nil, 0, fmt.Errorf("listing the sign-in feed: %w", err)
	}
	defer func() { closeutil.Report(rows.Close(), "rows") }()

	out := []SignInFeedEntry{}
	for rows.Next() {
		var e SignInFeedEntry
		var ua, reason string
		if err := rows.Scan(&e.Username, &e.CreatedAt, &e.IPAddress, &ua, &e.Succeeded, &reason); err != nil {
			return nil, 0, fmt.Errorf("scanning the sign-in feed: %w", err)
		}
		e.Browser = useragent.Browser(ua)
		if !e.Succeeded {
			e.Reason = signInReason(reason)
		}
		out = append(out, e)
	}
	return out, total, rows.Err()
}
