// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/plugin/services"
)

// Store sentinels.
var (
	ErrRouteNotFound = errors.New("ingress: route not found")
	ErrRouteExists   = errors.New("ingress: route already exists")
)

const routeColumns = `id, environment_id, host, path_prefix, strip_prefix, target, port, redirect_https,
auth_user, auth_hash, allow_ips, last_error, managed_by, created_at, updated_at, sleep_project, wake_url, wake_token, waf_mode`

// store is the plugin's data layer over the host's scoped DB handle.
type store struct{ db services.DBHandle }

// closeQuietly closes c on a best-effort basis; a failed close of a read-only
// cursor or stream leaves nothing to recover.
func closeQuietly(c interface{ Close() error }) {
	_ = c.Close()
}

func newID() string {
	var b [12]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("%x", time.Now().UnixNano())
	}
	return hex.EncodeToString(b[:])
}

func now() string { return time.Now().UTC().Format(time.RFC3339) }

func scanRoute(rows services.Rows) (Route, error) {
	var (
		r               Route
		strip, redirect int
		allow           string
	)
	if err := rows.Scan(&r.ID, &r.EnvironmentID, &r.Host, &r.PathPrefix, &strip, &r.Target, &r.Port, &redirect,
		&r.AuthUser, &r.AuthHash, &allow, &r.LastError, &r.ManagedBy, &r.CreatedAt, &r.UpdatedAt,
		&r.SleepProject, &r.WakeURL, &r.WakeToken, &r.WAFMode); err != nil {
		return r, err
	}
	r.Sleeping = r.SleepProject != ""
	r.StripPrefix, r.RedirectHTTPS = strip == 1, redirect == 1
	if r.WAFMode == "" {
		r.WAFMode = WAFOff
	}
	r.HasAuth = r.AuthUser != "" && r.AuthHash != ""
	if err := json.Unmarshal([]byte(allow), &r.AllowIPs); err != nil || r.AllowIPs == nil {
		r.AllowIPs = []string{}
	}
	return r, nil
}

func (s *store) routes(ctx context.Context, envID string) ([]Route, error) {
	rows, err := s.db.Query(ctx, `SELECT `+routeColumns+` FROM plugin_addon_ingress_routes WHERE environment_id = ? ORDER BY host, path_prefix LIMIT 1000`, envID)
	if err != nil {
		return nil, fmt.Errorf("listing routes: %w", err)
	}
	defer closeQuietly(rows)
	out := []Route{}
	for rows.Next() {
		r, err := scanRoute(rows)
		if err != nil {
			return nil, fmt.Errorf("scanning route: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *store) route(ctx context.Context, envID, id string) (Route, error) {
	rows, err := s.db.Query(ctx, `SELECT `+routeColumns+` FROM plugin_addon_ingress_routes WHERE environment_id = ? AND id = ?`, envID, id)
	if err != nil {
		return Route{}, fmt.Errorf("reading route: %w", err)
	}
	defer closeQuietly(rows)
	if !rows.Next() {
		return Route{}, ErrRouteNotFound
	}
	return scanRoute(rows)
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (s *store) insertRoute(ctx context.Context, r Route) error {
	allow, err := json.Marshal(r.AllowIPs)
	if err != nil {
		return fmt.Errorf("encoding allow-list: %w", err)
	}
	_, err = s.db.Exec(ctx, `INSERT INTO plugin_addon_ingress_routes
(id, environment_id, host, path_prefix, strip_prefix, target, port, redirect_https, auth_user, auth_hash, allow_ips, last_error, managed_by, created_at, updated_at,
 sleep_project, wake_url, wake_token)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, '', ?, ?, ?, ?, ?, ?)`,
		r.ID, r.EnvironmentID, r.Host, r.PathPrefix, b2i(r.StripPrefix), r.Target, r.Port, b2i(r.RedirectHTTPS),
		r.AuthUser, r.AuthHash, string(allow), r.ManagedBy, r.CreatedAt, r.UpdatedAt, r.SleepProject, r.WakeURL, r.WakeToken)
	if err != nil && strings.Contains(strings.ToLower(err.Error()), "unique") {
		return ErrRouteExists
	}
	return err
}

func (s *store) updateRoute(ctx context.Context, r Route) error {
	allow, err := json.Marshal(r.AllowIPs)
	if err != nil {
		return fmt.Errorf("encoding allow-list: %w", err)
	}
	n, err := s.db.Exec(ctx, `UPDATE plugin_addon_ingress_routes SET host = ?, path_prefix = ?, strip_prefix = ?, target = ?, port = ?,
redirect_https = ?, auth_user = ?, auth_hash = ?, allow_ips = ?, updated_at = ?, sleep_project = ?, wake_url = ?, wake_token = ?
WHERE environment_id = ? AND id = ?`,
		r.Host, r.PathPrefix, b2i(r.StripPrefix), r.Target, r.Port, b2i(r.RedirectHTTPS), r.AuthUser, r.AuthHash,
		string(allow), r.UpdatedAt, r.SleepProject, r.WakeURL, r.WakeToken, r.EnvironmentID, r.ID)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return ErrRouteExists
		}
		return err
	}
	if n == 0 {
		return ErrRouteNotFound
	}
	return nil
}

func (s *store) deleteRoute(ctx context.Context, envID, id string) error {
	n, err := s.db.Exec(ctx, `DELETE FROM plugin_addon_ingress_routes WHERE environment_id = ? AND id = ?`, envID, id)
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrRouteNotFound
	}
	// The foreign key cascades only where the connection enforces foreign keys; this does it either way.
	_, err = s.db.Exec(ctx, `DELETE FROM plugin_addon_ingress_waf_exclusions WHERE route_id = ?`, id)
	return err
}

func (s *store) setRouteErrors(ctx context.Context, envID string, errs map[string]string) error {
	if _, err := s.db.Exec(ctx, `UPDATE plugin_addon_ingress_routes SET last_error = '' WHERE environment_id = ?`, envID); err != nil {
		return err
	}
	for target, msg := range errs {
		if _, err := s.db.Exec(ctx, `UPDATE plugin_addon_ingress_routes SET last_error = ? WHERE environment_id = ? AND target = ?`, msg, envID, target); err != nil {
			return err
		}
	}
	return nil
}

func (s *store) controller(ctx context.Context, envID string) (*Controller, error) {
	rows, err := s.db.Query(ctx, `SELECT id, environment_id, acme_email, image, last_good_config, last_error FROM plugin_addon_ingress_controllers WHERE environment_id = ?`, envID)
	if err != nil {
		return nil, fmt.Errorf("reading controller: %w", err)
	}
	defer closeQuietly(rows)
	if !rows.Next() {
		return nil, nil
	}
	var c Controller
	if err := rows.Scan(&c.ID, &c.EnvironmentID, &c.AcmeEmail, &c.Image, &c.LastGood, &c.LastError); err != nil {
		return nil, err
	}
	return &c, nil
}

func (s *store) controllerEnvs(ctx context.Context) ([]string, error) {
	rows, err := s.db.Query(ctx, `SELECT environment_id FROM plugin_addon_ingress_controllers LIMIT 1000`)
	if err != nil {
		return nil, fmt.Errorf("listing controllers: %w", err)
	}
	defer closeQuietly(rows)
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func (s *store) saveController(ctx context.Context, c Controller) error {
	t := now()
	_, err := s.db.Exec(ctx, `INSERT INTO plugin_addon_ingress_controllers (id, environment_id, acme_email, image, last_good_config, last_error, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(environment_id) DO UPDATE SET acme_email = excluded.acme_email, image = excluded.image,
last_good_config = excluded.last_good_config, last_error = excluded.last_error, updated_at = excluded.updated_at`,
		newID(), c.EnvironmentID, c.AcmeEmail, c.Image, c.LastGood, c.LastError, t, t)
	return err
}

func (s *store) recordApply(ctx context.Context, envID, good, lastErr string) error {
	if good != "" {
		_, err := s.db.Exec(ctx, `UPDATE plugin_addon_ingress_controllers SET last_good_config = ?, last_error = ?, updated_at = ? WHERE environment_id = ?`, good, lastErr, now(), envID)
		return err
	}
	_, err := s.db.Exec(ctx, `UPDATE plugin_addon_ingress_controllers SET last_error = ?, updated_at = ? WHERE environment_id = ?`, lastErr, now(), envID)
	return err
}

func (s *store) deleteController(ctx context.Context, envID string) error {
	_, err := s.db.Exec(ctx, `DELETE FROM plugin_addon_ingress_controllers WHERE environment_id = ?`, envID)
	return err
}
