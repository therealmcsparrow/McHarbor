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
	"strconv"
	"strings"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/plugin/services"
)

// Store sentinels.
var (
	ErrRouteNotFound = errors.New("ingress: route not found")
	ErrRouteExists   = errors.New("ingress: route already exists")
)

// conflictedRouteMessage is what a flagged route reports in place of a proxy error.
const conflictedRouteMessage = "This route's path prefix ties an older route on the same host, so the proxy serves only the older one. Change the prefix or delete this route."

const routeColumns = `id, environment_id, host, path_prefix, strip_prefix, target, port, redirect_https,
auth_user, auth_hash, allow_ips, last_error, managed_by, created_at, updated_at, sleep_project, wake_url, wake_token, waf_mode, prefix_conflict`

// store is the plugin's data layer over the host's scoped DB handle. enc is the host's AES-256-GCM
// service (HostContext.Encryption). Two columns hold the wake token and are sealed with it on write and
// opened on read: routes.wake_token, and controllers.last_good_config, whose Caddyfile embeds the token of
// every parked route. Everything above the store sees plaintext; those columns never hold it. log is
// optional.
type store struct {
	db  services.DBHandle
	enc services.EncryptionHandle
	log pluginLogger
}

// errWakeTokenSealUnavailable refuses to store or open a wake token without the host encryption
// service, rather than keeping the bearer value in plaintext.
var errWakeTokenSealUnavailable = errors.New("ingress: wake token cannot be stored without encryption")

// isSealed reports whether v carries the host encryption service's v1 or v2 prefix. The plugin checks
// the prefix itself rather than importing the host's encryption package.
func isSealed(v string) bool {
	return strings.HasPrefix(v, "enc:v1:") || strings.HasPrefix(v, "enc:v2:")
}

// sealValue seals a wake token or a rendered config; an empty value stays empty.
func (s *store) sealValue(plain string) (string, error) {
	if plain == "" {
		return "", nil
	}
	if s.enc == nil {
		return "", errWakeTokenSealUnavailable
	}
	sealed, err := s.enc.EncryptString(plain)
	if err != nil {
		return "", fmt.Errorf("sealing value: %w", err)
	}
	return sealed, nil
}

// openValue returns the plaintext of a stored wake token or config. A value without the sealed prefix predates
// encryption and is returned as is until the backfill (sealPlaintext) rewrites it. A sealed value that does
// not open (wrong key, corruption) is an error and never comes back as plaintext.
func (s *store) openValue(stored string) (string, error) {
	if !isSealed(stored) {
		return stored, nil
	}
	if s.enc == nil {
		return "", errWakeTokenSealUnavailable
	}
	plain, err := s.enc.DecryptString(stored)
	if err != nil {
		return "", fmt.Errorf("opening value: %w", err)
	}
	return plain, nil
}

// sealBatchSize caps how many rows one backfill run seals, so a start never stalls on a large table.
const sealBatchSize = 1000

// sealExistingWakeTokens seals every wake token stored as plaintext before the store sealed on write.
// Each write is conditional on the value read, so a token saved in between is never overwritten, and a
// second run finds nothing to do. It returns how many rows it sealed.
func (s *store) sealExistingWakeTokens(ctx context.Context) (int, error) {
	return s.sealPlaintext(ctx, "plugin_addon_ingress_routes", "wake_token", "wake tokens")
}

// sealExistingConfigs does the same for the controllers' last-good Caddyfile, which embeds the wake
// token of every parked route.
func (s *store) sealExistingConfigs(ctx context.Context) (int, error) {
	return s.sealPlaintext(ctx, "plugin_addon_ingress_controllers", "last_good_config", "last-good configs")
}

// sealPlaintext seals the non-empty, unsealed values of table.column (both constants of this package,
// never user input), at most sealBatchSize per run. The write is conditional on the value read. When the
// cap stops the run it logs how many rows are still unsealed.
func (s *store) sealPlaintext(ctx context.Context, table, column, what string) (int, error) {
	if s.enc == nil {
		return 0, errWakeTokenSealUnavailable
	}
	notSealed := column + ` <> '' AND ` + column + ` NOT LIKE 'enc:v1:%' AND ` + column + ` NOT LIKE 'enc:v2:%'`
	rows, err := s.db.Query(ctx, `SELECT id, `+column+` FROM `+table+` WHERE `+notSealed+` ORDER BY id LIMIT `+strconv.Itoa(sealBatchSize))
	if err != nil {
		return 0, fmt.Errorf("selecting plaintext %s: %w", what, err)
	}
	type pending struct{ id, value string }
	var todo []pending
	for rows.Next() {
		var p pending
		if err := rows.Scan(&p.id, &p.value); err != nil {
			closeQuietly(rows)
			return 0, fmt.Errorf("scanning plaintext %s: %w", what, err)
		}
		todo = append(todo, p)
	}
	err = rows.Err()
	closeQuietly(rows) // release the cursor before writing on a single-connection database
	if err != nil {
		return 0, fmt.Errorf("reading plaintext %s: %w", what, err)
	}
	sealed := 0
	for _, p := range todo {
		cipher, err := s.sealValue(p.value)
		if err != nil {
			return sealed, fmt.Errorf("row %s: %w", p.id, err)
		}
		n, err := s.db.Exec(ctx, `UPDATE `+table+` SET `+column+` = ? WHERE id = ? AND `+column+` = ?`, cipher, p.id, p.value)
		if err != nil {
			return sealed, fmt.Errorf("sealing %s of row %s: %w", what, p.id, err)
		}
		sealed += int(n)
	}
	if len(todo) == sealBatchSize {
		s.logRemaining(ctx, table, notSealed, what)
	}
	return sealed, nil
}

// logRemaining warns how many rows the batch cap left unsealed. They stay readable as plaintext and are
// sealed by the next start.
func (s *store) logRemaining(ctx context.Context, table, notSealed, what string) {
	if s.log == nil {
		return
	}
	rows, err := s.db.Query(ctx, `SELECT COUNT(*) FROM `+table+` WHERE `+notSealed)
	if err != nil {
		s.log.Warn("ingress: sealing stopped at the batch cap; could not count the rest", "what", what, "error", err)
		return
	}
	defer closeQuietly(rows)
	var left int
	if !rows.Next() || rows.Scan(&left) != nil {
		return
	}
	if left > 0 {
		s.log.Warn("ingress: sealing stopped at the batch cap; the rest is sealed at the next start", "what", what, "remaining", left)
	}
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
		conflict        int
		allow           string
	)
	if err := rows.Scan(&r.ID, &r.EnvironmentID, &r.Host, &r.PathPrefix, &strip, &r.Target, &r.Port, &redirect,
		&r.AuthUser, &r.AuthHash, &allow, &r.LastError, &r.ManagedBy, &r.CreatedAt, &r.UpdatedAt,
		&r.SleepProject, &r.WakeURL, &r.WakeToken, &r.WAFMode, &conflict); err != nil {
		return r, err
	}
	token, err := s.openValue(r.WakeToken)
	if err != nil {
		// One unreadable token must not take the environment down with it: the route is returned with no
		// token and an error to show, and nothing is guessed in its place. Re-parking the stack sets a new one.
		token = ""
		r.LastError = "the stored wake token cannot be opened; park the stack again to set a new one"
		if s.log != nil {
			s.log.Error("ingress: wake token of a route cannot be opened", "route", r.ID, "error", err)
		}
	}
	r.WakeToken = token
	r.Sleeping = r.SleepProject != ""
	if r.PrefixConflict = conflict == 1; r.PrefixConflict {
		r.LastError = conflictedRouteMessage
	}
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
	wakeToken, err := s.sealValue(r.WakeToken)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(ctx, `INSERT INTO plugin_addon_ingress_routes
(id, environment_id, host, path_prefix, strip_prefix, target, port, redirect_https, auth_user, auth_hash, allow_ips, last_error, managed_by, created_at, updated_at,
 sleep_project, wake_url, wake_token, prefix_key)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, '', ?, ?, ?, ?, ?, ?, ?)`,
		r.ID, r.EnvironmentID, r.Host, r.PathPrefix, b2i(r.StripPrefix), r.Target, r.Port, b2i(r.RedirectHTTPS),
		r.AuthUser, r.AuthHash, string(allow), r.ManagedBy, r.CreatedAt, r.UpdatedAt, r.SleepProject, r.WakeURL, wakeToken, prefixKey(r.PathPrefix))
	if err != nil && strings.Contains(strings.ToLower(err.Error()), "unique") {
		return ErrRouteExists
	}
	return err
}

// storedPrefixKey is the unique-index key of r: its normalized prefix, or a key of its own while it
// is flagged (its id: a real key is empty or starts with a slash), so it never collides with the older route.
func storedPrefixKey(r Route) string {
	if r.PrefixConflict {
		return r.ID
	}
	return prefixKey(r.PathPrefix)
}

func (s *store) updateRoute(ctx context.Context, r Route) error {
	allow, err := json.Marshal(r.AllowIPs)
	if err != nil {
		return fmt.Errorf("encoding allow-list: %w", err)
	}
	wakeToken, err := s.sealValue(r.WakeToken)
	if err != nil {
		return err
	}
	n, err := s.db.Exec(ctx, `UPDATE plugin_addon_ingress_routes SET host = ?, path_prefix = ?, strip_prefix = ?, target = ?, port = ?,
redirect_https = ?, auth_user = ?, auth_hash = ?, allow_ips = ?, updated_at = ?, sleep_project = ?, wake_url = ?, wake_token = ?, prefix_key = ?, prefix_conflict = ?
WHERE environment_id = ? AND id = ?`,
		r.Host, r.PathPrefix, b2i(r.StripPrefix), r.Target, r.Port, b2i(r.RedirectHTTPS), r.AuthUser, r.AuthHash,
		string(allow), r.UpdatedAt, r.SleepProject, r.WakeURL, wakeToken, storedPrefixKey(r), b2i(r.PrefixConflict), r.EnvironmentID, r.ID)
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
	// The last-good config is only the rollback copy. One that cannot be opened is dropped (the callers
	// render a fresh one) instead of failing the controller.
	if good, err := s.openValue(c.LastGood); err != nil {
		c.LastGood = ""
		if s.log != nil {
			s.log.Error("ingress: the last-good config cannot be opened; it will be rendered again", "environment", envID, "error", err)
		}
	} else {
		c.LastGood = good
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
	good, err := s.sealValue(c.LastGood)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(ctx, `INSERT INTO plugin_addon_ingress_controllers (id, environment_id, acme_email, image, last_good_config, last_error, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(environment_id) DO UPDATE SET acme_email = excluded.acme_email, image = excluded.image,
last_good_config = excluded.last_good_config, last_error = excluded.last_error, updated_at = excluded.updated_at`,
		newID(), c.EnvironmentID, c.AcmeEmail, c.Image, good, c.LastError, t, t)
	return err
}

func (s *store) recordApply(ctx context.Context, envID, good, lastErr string) error {
	if good != "" {
		sealed, err := s.sealValue(good)
		if err != nil {
			return err
		}
		_, err = s.db.Exec(ctx, `UPDATE plugin_addon_ingress_controllers SET last_good_config = ?, last_error = ?, updated_at = ? WHERE environment_id = ?`, sealed, lastErr, now(), envID)
		return err
	}
	_, err := s.db.Exec(ctx, `UPDATE plugin_addon_ingress_controllers SET last_error = ?, updated_at = ? WHERE environment_id = ?`, lastErr, now(), envID)
	return err
}

func (s *store) deleteController(ctx context.Context, envID string) error {
	_, err := s.db.Exec(ctx, `DELETE FROM plugin_addon_ingress_controllers WHERE environment_id = ?`, envID)
	return err
}
