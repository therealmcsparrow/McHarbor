// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/plugin/services"
)

const tunnelColumns = `id, environment_id, name, provider, placement, stack, network, token_secret, api_token_secret,
account_id, cf_tunnel_id, zone_id, zone_name, node_name, tailnet_domain, container, last_error, created_at, updated_at`

const exposureColumns = `id, tunnel_id, hostname, target, port, listen_port, funnel, managed_by, last_error, dns_record_id, container, suspended, suspended_at, created_at`

// store is the plugin's data layer over the host's scoped DB handle.
type store struct{ db services.DBHandle }

func closeQuietly(c interface{ Close() error }) { _ = c.Close() }

func newID() string {
	var b [12]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("%024x", time.Now().UnixNano())
	}
	return hex.EncodeToString(b[:])
}

func now() string { return time.Now().UTC().Format(time.RFC3339) }

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func scanTunnel(rows services.Rows) (Tunnel, error) {
	var t Tunnel
	err := rows.Scan(&t.ID, &t.EnvironmentID, &t.Name, &t.Provider, &t.Placement, &t.Stack, &t.Network, &t.TokenSecret,
		&t.APITokenSecret, &t.AccountID, &t.TunnelID, &t.ZoneID, &t.ZoneName, &t.NodeName, &t.TailnetDomain,
		&t.Container, &t.LastError, &t.CreatedAt, &t.UpdatedAt)
	return t, err
}

func scanExposure(rows services.Rows) (Exposure, error) {
	var (
		e                 Exposure
		funnel, suspended int
	)
	err := rows.Scan(&e.ID, &e.TunnelID, &e.Hostname, &e.Target, &e.Port, &e.ListenPort, &funnel, &e.ManagedBy, &e.LastError,
		&e.DNSRecordID, &e.Container, &suspended, &e.SuspendedAt, &e.CreatedAt)
	e.Funnel, e.Suspended = funnel == 1, suspended == 1
	return e, err
}

func (s *store) tunnels(ctx context.Context, envID string) ([]Tunnel, error) {
	rows, err := s.db.Query(ctx, `SELECT `+tunnelColumns+` FROM plugin_addon_tunnel_tunnels WHERE environment_id = ? ORDER BY name LIMIT 1000`, envID)
	if err != nil {
		return nil, fmt.Errorf("listing tunnels: %w", err)
	}
	defer closeQuietly(rows)
	out := []Tunnel{}
	for rows.Next() {
		t, err := scanTunnel(rows)
		if err != nil {
			return nil, fmt.Errorf("scanning tunnel: %w", err)
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *store) tunnel(ctx context.Context, envID, id string) (Tunnel, error) {
	rows, err := s.db.Query(ctx, `SELECT `+tunnelColumns+` FROM plugin_addon_tunnel_tunnels WHERE environment_id = ? AND id = ?`, envID, id)
	if err != nil {
		return Tunnel{}, fmt.Errorf("reading tunnel: %w", err)
	}
	defer closeQuietly(rows)
	if !rows.Next() {
		return Tunnel{}, ErrTunnelNotFound
	}
	return scanTunnel(rows)
}

func (s *store) insertTunnel(ctx context.Context, t Tunnel) error {
	_, err := s.db.Exec(ctx, `INSERT INTO plugin_addon_tunnel_tunnels (`+tunnelColumns+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		t.ID, t.EnvironmentID, t.Name, t.Provider, t.Placement, t.Stack, t.Network, t.TokenSecret, t.APITokenSecret,
		t.AccountID, t.TunnelID, t.ZoneID, t.ZoneName, t.NodeName, t.TailnetDomain, t.Container, t.LastError, t.CreatedAt, t.UpdatedAt)
	if err != nil {
		return fmt.Errorf("inserting tunnel: %w", err)
	}
	return nil
}

func (s *store) deleteTunnel(ctx context.Context, id string) error {
	if _, err := s.db.Exec(ctx, `DELETE FROM plugin_addon_tunnel_exposures WHERE tunnel_id = ?`, id); err != nil {
		return fmt.Errorf("deleting exposures: %w", err)
	}
	if _, err := s.db.Exec(ctx, `DELETE FROM plugin_addon_tunnel_tunnels WHERE id = ?`, id); err != nil {
		return fmt.Errorf("deleting tunnel: %w", err)
	}
	return nil
}

func (s *store) tunnelIDs(ctx context.Context, envID string) (map[string]bool, error) {
	rows, err := s.db.Query(ctx, `SELECT id FROM plugin_addon_tunnel_tunnels WHERE environment_id = ? LIMIT 1000`, envID)
	if err != nil {
		return nil, fmt.Errorf("listing tunnel ids: %w", err)
	}
	defer closeQuietly(rows)
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scanning tunnel id: %w", err)
		}
		out[id] = true
	}
	return out, rows.Err()
}

func (s *store) exposures(ctx context.Context, tunnelID string) ([]Exposure, error) {
	rows, err := s.db.Query(ctx, `SELECT `+exposureColumns+` FROM plugin_addon_tunnel_exposures WHERE tunnel_id = ? ORDER BY hostname, listen_port LIMIT 1000`, tunnelID)
	if err != nil {
		return nil, fmt.Errorf("listing exposures: %w", err)
	}
	defer closeQuietly(rows)
	out := []Exposure{}
	for rows.Next() {
		e, err := scanExposure(rows)
		if err != nil {
			return nil, fmt.Errorf("scanning exposure: %w", err)
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *store) exposureCount(ctx context.Context, tunnelID string) (int, error) {
	rows, err := s.db.Query(ctx, `SELECT COUNT(*) FROM plugin_addon_tunnel_exposures WHERE tunnel_id = ?`, tunnelID)
	if err != nil {
		return 0, fmt.Errorf("counting exposures: %w", err)
	}
	defer closeQuietly(rows)
	n := 0
	if rows.Next() {
		if err := rows.Scan(&n); err != nil {
			return 0, fmt.Errorf("scanning count: %w", err)
		}
	}
	return n, rows.Err()
}

func (s *store) insertExposure(ctx context.Context, e Exposure) error {
	_, err := s.db.Exec(ctx, `INSERT INTO plugin_addon_tunnel_exposures (`+exposureColumns+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		e.ID, e.TunnelID, e.Hostname, e.Target, e.Port, e.ListenPort, b2i(e.Funnel), e.ManagedBy, e.LastError,
		e.DNSRecordID, e.Container, b2i(e.Suspended), e.SuspendedAt, e.CreatedAt)
	if err != nil {
		return fmt.Errorf("inserting exposure: %w", err)
	}
	return nil
}

func (s *store) setSuspended(ctx context.Context, id string, suspended bool, at string) error {
	if _, err := s.db.Exec(ctx, `UPDATE plugin_addon_tunnel_exposures SET suspended = ?, suspended_at = ? WHERE id = ?`, b2i(suspended), at, id); err != nil {
		return fmt.Errorf("recording exposure state: %w", err)
	}
	return nil
}

// environmentsWithTunnels lists every environment that has a tunnel, for the janitor.
func (s *store) environmentsWithTunnels(ctx context.Context) ([]string, error) {
	rows, err := s.db.Query(ctx, `SELECT DISTINCT environment_id FROM plugin_addon_tunnel_tunnels LIMIT 1000`)
	if err != nil {
		return nil, fmt.Errorf("listing environments: %w", err)
	}
	defer closeQuietly(rows)
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scanning environment: %w", err)
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func (s *store) deleteExposure(ctx context.Context, id string) error {
	if _, err := s.db.Exec(ctx, `DELETE FROM plugin_addon_tunnel_exposures WHERE id = ?`, id); err != nil {
		return fmt.Errorf("deleting exposure: %w", err)
	}
	return nil
}
