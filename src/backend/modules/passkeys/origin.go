// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package passkeys

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"

	"github.com/rs/xid"

	"github.com/therealmcsparrow/mcharbor/core/db"
)

// originKey is the settings row holding McHarbor's web address. Empty means passkeys are off. It is set by an
// administrator and never taken from a request: whoever chooses it decides which site may ask for the keys.
const originKey = "passkeys.origin"

var errBadOrigin = errors.New("passkeys: not a usable web address")

// parseOrigin normalises an address such as https://harbor.example.com:8705 and returns its host name, which
// is what a passkey is tied to. Browsers refuse passkeys on an IP address and, except for localhost, on http.
func parseOrigin(raw string) (origin, host string, err error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || strings.Trim(u.Path, "/") != "" {
		return "", "", errBadOrigin
	}
	host = strings.ToLower(u.Hostname())
	local := host == "localhost" || strings.HasSuffix(host, ".localhost")
	if (u.Scheme != "https" && (u.Scheme != "http" || !local)) || net.ParseIP(host) != nil || strings.HasSuffix(host, ".") {
		return "", "", errBadOrigin
	}
	if !local && !strings.Contains(host, ".") {
		return "", "", errBadOrigin
	}
	origin = u.Scheme + "://" + host
	if port := u.Port(); port != "" && (u.Scheme != "https" || port != "443") && (u.Scheme != "http" || port != "80") {
		origin += ":" + port
	}
	return origin, host, nil
}

// Origin returns the configured address and its host; both empty while passkeys are off.
func (s *Service) Origin(ctx context.Context) (origin, host string, err error) {
	var raw string
	err = s.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ? LIMIT 1`, originKey).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && strings.TrimSpace(raw) == "") {
		return "", "", nil
	}
	if err != nil {
		return "", "", fmt.Errorf("reading the passkey address: %w", err)
	}
	origin, host, err = parseOrigin(raw)
	if errors.Is(err, errBadOrigin) {
		return "", "", nil // a value written by hand that no browser would accept reads as off
	}
	return origin, host, err
}

// SetOrigin stores the address, or turns passkeys off with an empty one.
func (s *Service) SetOrigin(ctx context.Context, raw string) (string, error) {
	origin := ""
	if strings.TrimSpace(raw) != "" {
		var err error
		if origin, _, err = parseOrigin(raw); err != nil {
			return "", err
		}
	}
	now := time.Now().UTC().Format(time.RFC3339)
	return origin, db.TxContext(ctx, s.db, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE settings SET value = ?, updated_at = ? WHERE key = ?`, origin, now, originKey)
		if err != nil {
			return fmt.Errorf("updating the passkey address: %w", err)
		}
		if db.RowsAffected(res) > 0 {
			return nil
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO settings (id, key, value, category, updated_at) VALUES (?, ?, ?, ?, ?)`,
			xid.New().String(), originKey, origin, "security", now); err != nil {
			return fmt.Errorf("storing the passkey address: %w", err)
		}
		return nil
	})
}
