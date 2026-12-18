// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"fmt"
)

// wafEventRetentionRows is the most events one environment keeps; the oldest go first.
const wafEventRetentionRows = 100000

// WAFEvent is one rule match the controller logged, already stripped of personal detail: the path has
// no query string and the client address is cut to its network.
type WAFEvent struct {
	ID            string `json:"id"`
	EnvironmentID string `json:"environmentId"`
	RouteID       string `json:"routeId"`
	Host          string `json:"host"`
	Path          string `json:"path"`
	RuleID        int    `json:"ruleId"`
	Message       string `json:"message"`
	Severity      string `json:"severity"`
	Action        string `json:"action"`
	ClientNet     string `json:"clientNet"`
	At            string `json:"at"`
	key           string
}

func (s *store) wafSettings(ctx context.Context, envID string) (WAFSettings, error) {
	rows, err := s.db.Query(ctx, `SELECT environment_id, paranoia_level, inbound_threshold, request_body_limit_mib, image_switched_at,
updated_by, updated_at FROM plugin_addon_ingress_waf_settings WHERE environment_id = ?`, envID)
	if err != nil {
		return WAFSettings{}, fmt.Errorf("reading firewall settings: %w", err)
	}
	defer closeQuietly(rows)
	if !rows.Next() {
		return defaultWAFSettings(envID), rows.Err()
	}
	var w WAFSettings
	if err := rows.Scan(&w.EnvironmentID, &w.ParanoiaLevel, &w.InboundThreshold, &w.RequestBodyLimitMiB, &w.ImageSwitchedAt,
		&w.UpdatedBy, &w.UpdatedAt); err != nil {
		return w, err
	}
	return w, nil
}

func (s *store) saveWAFSettings(ctx context.Context, w WAFSettings) error {
	_, err := s.db.Exec(ctx, `INSERT INTO plugin_addon_ingress_waf_settings
(environment_id, paranoia_level, inbound_threshold, request_body_limit_mib, image_switched_at, updated_by, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(environment_id) DO UPDATE SET paranoia_level = excluded.paranoia_level, inbound_threshold = excluded.inbound_threshold,
request_body_limit_mib = excluded.request_body_limit_mib, image_switched_at = excluded.image_switched_at,
updated_by = excluded.updated_by, updated_at = excluded.updated_at`,
		w.EnvironmentID, w.ParanoiaLevel, w.InboundThreshold, w.RequestBodyLimitMiB, w.ImageSwitchedAt, w.UpdatedBy, now())
	return err
}

func (s *store) setRouteWAFMode(ctx context.Context, envID, id string, mode WAFMode) error {
	n, err := s.db.Exec(ctx, `UPDATE plugin_addon_ingress_routes SET waf_mode = ?, updated_at = ? WHERE environment_id = ? AND id = ?`,
		string(mode), now(), envID, id)
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrRouteNotFound
	}
	return nil
}

const exclusionColumns = `e.id, e.route_id, e.kind, e.rule_id, e.target_kind, e.target_name, e.note, e.created_by, e.created_at`

// exclusions lists the environment's exclusions by route, joined through the routes table so one
// environment can never read or render another's.
func (s *store) exclusions(ctx context.Context, envID string) (map[string][]WAFExclusion, error) {
	rows, err := s.db.Query(ctx, `SELECT `+exclusionColumns+` FROM plugin_addon_ingress_waf_exclusions e
JOIN plugin_addon_ingress_routes r ON r.id = e.route_id WHERE r.environment_id = ? ORDER BY e.created_at, e.id LIMIT 10000`, envID)
	if err != nil {
		return nil, fmt.Errorf("listing firewall exclusions: %w", err)
	}
	defer closeQuietly(rows)
	out := map[string][]WAFExclusion{}
	for rows.Next() {
		var e WAFExclusion
		if err := rows.Scan(&e.ID, &e.RouteID, &e.Kind, &e.RuleID, &e.TargetKind, &e.TargetName, &e.Note, &e.CreatedBy, &e.CreatedAt); err != nil {
			return nil, err
		}
		out[e.RouteID] = append(out[e.RouteID], e)
	}
	return out, rows.Err()
}

func (s *store) insertExclusion(ctx context.Context, e WAFExclusion) error {
	_, err := s.db.Exec(ctx, `INSERT INTO plugin_addon_ingress_waf_exclusions
(id, route_id, kind, rule_id, target_kind, target_name, note, created_by, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		e.ID, e.RouteID, e.Kind, e.RuleID, e.TargetKind, e.TargetName, e.Note, e.CreatedBy, e.CreatedAt)
	return err
}

func (s *store) deleteExclusion(ctx context.Context, routeID, id string) error {
	n, err := s.db.Exec(ctx, `DELETE FROM plugin_addon_ingress_waf_exclusions WHERE route_id = ? AND id = ?`, routeID, id)
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrExclusionNotFound
	}
	return nil
}

func (s *store) insertWAFEvent(ctx context.Context, e WAFEvent) error {
	_, err := s.db.Exec(ctx, `INSERT OR IGNORE INTO plugin_addon_ingress_waf_events
(id, environment_id, route_id, host, path, rule_id, message, severity, action, client_net, at, event_key)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		newID(), e.EnvironmentID, e.RouteID, e.Host, e.Path, e.RuleID, e.Message, e.Severity, e.Action, e.ClientNet, e.At, e.key)
	return err
}

// wafEvents lists the newest events of an environment, optionally one route's, at or after since.
func (s *store) wafEvents(ctx context.Context, envID, routeID, since string, limit int) ([]WAFEvent, error) {
	q := `SELECT id, environment_id, route_id, host, path, rule_id, message, severity, action, client_net, at
FROM plugin_addon_ingress_waf_events WHERE environment_id = ? AND at >= ?`
	args := []any{envID, since}
	if routeID != "" {
		q += ` AND route_id = ?`
		args = append(args, routeID)
	}
	q += ` ORDER BY at DESC, id LIMIT ?`
	args = append(args, limit)
	rows, err := s.db.Query(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("listing firewall events: %w", err)
	}
	defer closeQuietly(rows)
	out := []WAFEvent{}
	for rows.Next() {
		var e WAFEvent
		if err := rows.Scan(&e.ID, &e.EnvironmentID, &e.RouteID, &e.Host, &e.Path, &e.RuleID, &e.Message, &e.Severity,
			&e.Action, &e.ClientNet, &e.At); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// blockedCounts counts blocked events per route in [from, to).
func (s *store) blockedCounts(ctx context.Context, envID, from, to string) (map[string]int, error) {
	rows, err := s.db.Query(ctx, `SELECT route_id, COUNT(*) FROM plugin_addon_ingress_waf_events
WHERE environment_id = ? AND action = 'blocked' AND at >= ? AND at < ? GROUP BY route_id LIMIT 1000`, envID, from, to)
	if err != nil {
		return nil, fmt.Errorf("counting blocked requests: %w", err)
	}
	defer closeQuietly(rows)
	out := map[string]int{}
	for rows.Next() {
		var id string
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		out[id] = n
	}
	return out, rows.Err()
}

// trimWAFEvents enforces the retention: nothing older than cutoff, and at most maxRows per environment.
func (s *store) trimWAFEvents(ctx context.Context, envID, cutoff string, maxRows int) error {
	if _, err := s.db.Exec(ctx, `DELETE FROM plugin_addon_ingress_waf_events WHERE environment_id = ? AND at < ?`, envID, cutoff); err != nil {
		return fmt.Errorf("trimming old firewall events: %w", err)
	}
	_, err := s.db.Exec(ctx, `DELETE FROM plugin_addon_ingress_waf_events WHERE environment_id = ? AND id IN (
SELECT id FROM plugin_addon_ingress_waf_events WHERE environment_id = ? ORDER BY at DESC, id DESC LIMIT -1 OFFSET ?)`,
		envID, envID, maxRows)
	if err != nil {
		return fmt.Errorf("trimming surplus firewall events: %w", err)
	}
	return nil
}

// claimWAFCursor takes or renews this node's lease on an environment's log cursor. HostContext offers
// no leader coordinator, so the lease row is what keeps two nodes from reading the same log twice.
func (s *store) claimWAFCursor(ctx context.Context, envID, node, nowTS, until string) (bool, error) {
	if _, err := s.db.Exec(ctx, `INSERT OR IGNORE INTO plugin_addon_ingress_waf_cursor (environment_id) VALUES (?)`, envID); err != nil {
		return false, fmt.Errorf("creating the firewall log cursor: %w", err)
	}
	n, err := s.db.Exec(ctx, `UPDATE plugin_addon_ingress_waf_cursor SET lease_owner = ?, lease_until = ?
WHERE environment_id = ? AND (lease_owner = ? OR lease_owner = '' OR lease_until < ?)`, node, until, envID, node, nowTS)
	if err != nil {
		return false, fmt.Errorf("claiming the firewall log cursor: %w", err)
	}
	return n == 1, nil
}

func (s *store) wafCursor(ctx context.Context, envID string) (string, error) {
	rows, err := s.db.Query(ctx, `SELECT since FROM plugin_addon_ingress_waf_cursor WHERE environment_id = ?`, envID)
	if err != nil {
		return "", fmt.Errorf("reading the firewall log cursor: %w", err)
	}
	defer closeQuietly(rows)
	if !rows.Next() {
		return "", rows.Err()
	}
	var since string
	err = rows.Scan(&since)
	return since, err
}

func (s *store) setWAFCursor(ctx context.Context, envID, node, since string) error {
	_, err := s.db.Exec(ctx, `UPDATE plugin_addon_ingress_waf_cursor SET since = ? WHERE environment_id = ? AND lease_owner = ?`,
		since, envID, node)
	return err
}
