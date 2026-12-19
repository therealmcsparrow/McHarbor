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

// store is the plugin's data layer over the host's scoped DB handle. enc is the host's AES-256-GCM
// service (HostContext.Encryption); the wake token is sealed with it on write and opened on read, so
// everything above the store sees plaintext and the database never holds it.
type store struct {
	db  services.DBHandle
	enc services.EncryptionHandle
}

// errWakeTokenSealUnavailable refuses to store or open a wake token without the host encryption
// service, rather than keeping the bearer value in plaintext.
var errWakeTokenSealUnavailable = errors.New("ingress: wake token cannot be stored without encryption")

// isSealed reports whether v carries the host encryption service's v1 or v2 prefix. The plugin checks
// the prefix itself rather than importing the host's encryption package.
func isSealed(v string) bool {
	return strings.HasPrefix(v, "enc:v1:") || strings.HasPrefix(v, "enc:v2:")
}

func (s *store) sealToken(plain string) (string, error) {
	if plain == "" {
		return "", nil
	}
	if s.enc == nil {
		return "", errWakeTokenSealUnavailable
	}
	sealed, err := s.enc.EncryptString(plain)
	if err != nil {
		return "", fmt.Errorf("sealing wake token: %w", err)
	}
	return sealed, nil
}

// openToken returns the plaintext of a stored wake token. A value without the sealed prefix predates
// encryption and is returned as is until sealExistingWakeTokens rewrites it. A sealed value that does
// not open (wrong key, corruption) is an error and never comes back as a token.
func (s *store) openToken(stored string) (string, error) {
	if !isSealed(stored) {
		return stored, nil
	}
	if s.enc == nil {
		return "", errWakeTokenSealUnavailable
	}
	plain, err := s.enc.DecryptString(stored)
	if err != nil {
		return "", fmt.Errorf("opening wake token: %w", err)
	}
	return plain, nil
}

// sealExistingWakeTokens seals every wake token stored as plaintext before the store sealed on write.
// Each write is conditional on the value read, so a token saved in between is never overwritten, and a
// second run finds nothing to do. It returns how many rows it sealed.
func (s *store) sealExistingWakeTokens(ctx context.Context) (int, error) {
	if s.enc == nil {
		return 0, errWakeTokenSealUnavailable
	}
	rows, err := s.db.Query(ctx, `SELECT id, wake_token FROM plugin_addon_ingress_routes
WHERE wake_token <> '' AND wake_token NOT LIKE 'enc:v1:%' AND wake_token NOT LIKE 'enc:v2:%' ORDER BY id LIMIT 1000`)
	if err != nil {
		return 0, fmt.Errorf("selecting plaintext wake tokens: %w", err)
	}
	type pending struct{ id, token string }
	var todo []pending
	for rows.Next() {
		var p pending
		if err := rows.Scan(&p.id, &p.token); err != nil {
			closeQuietly(rows)
			return 0, fmt.Errorf("scanning plaintext wake token: %w", err)
		}
		todo = append(todo, p)
	}
	err = rows.Err()
	closeQuietly(rows) // release the cursor before writing on a single-connection database
	if err != nil {
		return 0, fmt.Errorf("reading plaintext wake tokens: %w", err)
	}
	sealed := 0
	for _, p := range todo {
		cipher, err := s.sealToken(p.token)
		if err != nil {
			return sealed, fmt.Errorf("route %s: %w", p.id, err)
		}
		n, err := s.db.Exec(ctx, `UPDATE plugin_addon_ingress_routes SET wake_token = ? WHERE id = ? AND wake_token = ?`, cipher, p.id, p.token)
		if err != nil {
			return sealed, fmt.Errorf("sealing wake token of route %s: %w", p.id, err)
		}
		sealed += int(n)
	}
	return sealed, nil
}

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

func (s *store) scanRoute(rows services.Rows) (Route, error) {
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
	token, err := s.openToken(r.WakeToken)
	if err != nil {
		return Route{}, fmt.Errorf("route %s: %w", r.ID, err)
	}
	r.WakeToken = token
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
		r, err := s.scanRoute(rows)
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
	return s.scanRoute(rows)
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
	wakeToken, err := s.sealToken(r.WakeToken)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(ctx, `INSERT INTO plugin_addon_ingress_routes
(id, environment_id, host, path_prefix, strip_prefix, target, port, redirect_https, auth_user, auth_hash, allow_ips, last_error, managed_by, created_at, updated_at,
 sleep_project, wake_url, wake_token)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, '', ?, ?, ?, ?, ?, ?)`,
		r.ID, r.EnvironmentID, r.Host, r.PathPrefix, b2i(r.StripPrefix), r.Target, r.Port, b2i(r.RedirectHTTPS),
		r.AuthUser, r.AuthHash, string(allow), r.ManagedBy, r.CreatedAt, r.UpdatedAt, r.SleepProject, r.WakeURL, wakeToken)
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
	wakeToken, err := s.sealToken(r.WakeToken)
	if err != nil {
		return err
	}
	n, err := s.db.Exec(ctx, `UPDATE plugin_addon_ingress_routes SET host = ?, path_prefix = ?, strip_prefix = ?, target = ?, port = ?,
redirect_https = ?, auth_user = ?, auth_hash = ?, allow_ips = ?, updated_at = ?, sleep_project = ?, wake_url = ?, wake_token = ?
WHERE environment_id = ? AND id = ?`,
		r.Host, r.PathPrefix, b2i(r.StripPrefix), r.Target, r.Port, b2i(r.RedirectHTTPS), r.AuthUser, r.AuthHash,
		string(allow), r.UpdatedAt, r.SleepProject, r.WakeURL, wakeToken, r.EnvironmentID, r.ID)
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
