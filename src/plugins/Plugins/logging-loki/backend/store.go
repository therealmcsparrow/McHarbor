// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"fmt"

	"github.com/therealmcsparrow/mcharbor/core/plugin/services"
)

const storeColumns = `mode, environment_id, url, host_port, auth_kind, auth_secret, auth_sealed, read_token_sealed,
tenant_mode, loki_digest, gateway_digest, status, last_error, updated_at, upstream_url, tls_cert, tls_key_sealed`

const shipperColumns = `environment_id, kind, target, container_id, push_token_hash, push_token_sealed, status, last_error, updated_at, shared_ack_by, shared_ack_at`

// db is the plugin's data layer over the host's handle, scoped to plugin_logging_loki_* tables.
type db struct{ h services.DBHandle }

func closeRows(r services.Rows) {
	if err := r.Close(); err != nil {
		return
	}
}

// store returns the one store row, or ErrNoStore.
func (d *db) store(ctx context.Context) (Store, error) {
	rows, err := d.h.Query(ctx, `SELECT `+storeColumns+` FROM plugin_logging_loki_store WHERE id = 1`)
	if err != nil {
		return Store{}, fmt.Errorf("reading the store: %w", err)
	}
	defer closeRows(rows)
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return Store{}, fmt.Errorf("reading the store: %w", err)
		}
		return Store{}, ErrNoStore
	}
	var s Store
	if err := rows.Scan(&s.Mode, &s.EnvironmentID, &s.URL, &s.HostPort, &s.AuthKind, &s.AuthSecret, &s.authSealed,
		&s.readTokenSealed, &s.TenantMode, &s.LokiDigest, &s.GatewayDigest, &s.Status, &s.LastError, &s.UpdatedAt,
		&s.UpstreamURL, &s.tlsCert, &s.tlsKeySealed); err != nil {
		return Store{}, fmt.Errorf("scanning the store: %w", err)
	}
	s.Fingerprint = certFingerprint(s.tlsCert)
	return s, nil
}

// putStore writes the one store row.
func (d *db) putStore(ctx context.Context, s Store) error {
	_, err := d.h.Exec(ctx, `INSERT INTO plugin_logging_loki_store (id, `+storeColumns+`)
		VALUES (1, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET mode = excluded.mode, environment_id = excluded.environment_id, url = excluded.url,
		upstream_url = excluded.upstream_url, tls_cert = excluded.tls_cert, tls_key_sealed = excluded.tls_key_sealed,
		host_port = excluded.host_port, auth_kind = excluded.auth_kind, auth_secret = excluded.auth_secret,
		auth_sealed = excluded.auth_sealed, read_token_sealed = excluded.read_token_sealed, tenant_mode = excluded.tenant_mode,
		loki_digest = excluded.loki_digest, gateway_digest = excluded.gateway_digest, status = excluded.status,
		last_error = excluded.last_error, updated_at = excluded.updated_at`,
		s.Mode, s.EnvironmentID, s.URL, s.HostPort, s.AuthKind, s.AuthSecret, s.authSealed, s.readTokenSealed,
		s.TenantMode, s.LokiDigest, s.GatewayDigest, s.Status, s.LastError, now(), s.UpstreamURL, s.tlsCert, s.tlsKeySealed)
	if err != nil {
		return fmt.Errorf("writing the store: %w", err)
	}
	return nil
}

// setStoreStatus records the store's state after a deploy step.
func (d *db) setStoreStatus(ctx context.Context, status, lastError string) error {
	if _, err := d.h.Exec(ctx, `UPDATE plugin_logging_loki_store SET status = ?, last_error = ?, updated_at = ? WHERE id = 1`,
		status, lastError, now()); err != nil {
		return fmt.Errorf("updating the store status: %w", err)
	}
	return nil
}

// deleteAll forgets the store, every shipper and every tenant: removing the store removes the logs.
func (d *db) deleteAll(ctx context.Context) error {
	for _, q := range []string{
		`DELETE FROM plugin_logging_loki_store`,
		`DELETE FROM plugin_logging_loki_shippers`,
		`DELETE FROM plugin_logging_loki_tenants`,
	} {
		if _, err := d.h.Exec(ctx, q); err != nil {
			return fmt.Errorf("forgetting the store: %w", err)
		}
	}
	return nil
}

func scanShipper(rows services.Rows) (Shipper, error) {
	var s Shipper
	err := rows.Scan(&s.EnvironmentID, &s.Kind, &s.Target, &s.ContainerID, &s.pushTokenHash, &s.pushTokenSealed, &s.Status, &s.LastError, &s.UpdatedAt,
		&s.SharedAckBy, &s.SharedAckAt)
	return s, err
}

func (d *db) shippers(ctx context.Context) ([]Shipper, error) {
	rows, err := d.h.Query(ctx, `SELECT `+shipperColumns+` FROM plugin_logging_loki_shippers ORDER BY environment_id LIMIT 1000`)
	if err != nil {
		return nil, fmt.Errorf("listing shippers: %w", err)
	}
	defer closeRows(rows)
	out := []Shipper{}
	for rows.Next() {
		s, err := scanShipper(rows)
		if err != nil {
			return nil, fmt.Errorf("scanning a shipper: %w", err)
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (d *db) shipper(ctx context.Context, envID string) (Shipper, error) {
	rows, err := d.h.Query(ctx, `SELECT `+shipperColumns+` FROM plugin_logging_loki_shippers WHERE environment_id = ?`, envID)
	if err != nil {
		return Shipper{}, fmt.Errorf("reading a shipper: %w", err)
	}
	defer closeRows(rows)
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return Shipper{}, fmt.Errorf("reading a shipper: %w", err)
		}
		return Shipper{}, ErrNoShipper
	}
	s, err := scanShipper(rows)
	if err != nil {
		return Shipper{}, fmt.Errorf("scanning a shipper: %w", err)
	}
	return s, nil
}

func (d *db) putShipper(ctx context.Context, s Shipper) error {
	_, err := d.h.Exec(ctx, `INSERT INTO plugin_logging_loki_shippers (`+shipperColumns+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (environment_id) DO UPDATE SET kind = excluded.kind, target = excluded.target, container_id = excluded.container_id,
		push_token_hash = excluded.push_token_hash, push_token_sealed = excluded.push_token_sealed, status = excluded.status,
		last_error = excluded.last_error, updated_at = excluded.updated_at,
		shared_ack_by = excluded.shared_ack_by, shared_ack_at = excluded.shared_ack_at`,
		s.EnvironmentID, s.Kind, s.Target, s.ContainerID, s.pushTokenHash, s.pushTokenSealed, s.Status, s.LastError, now(),
		s.SharedAckBy, s.SharedAckAt)
	if err != nil {
		return fmt.Errorf("writing a shipper: %w", err)
	}
	return nil
}

func (d *db) deleteShipper(ctx context.Context, envID string) error {
	if _, err := d.h.Exec(ctx, `DELETE FROM plugin_logging_loki_shippers WHERE environment_id = ?`, envID); err != nil {
		return fmt.Errorf("forgetting a shipper: %w", err)
	}
	return nil
}

func (d *db) tenants(ctx context.Context) ([]Tenant, error) {
	rows, err := d.h.Query(ctx, `SELECT environment_id, retention_days, ingest_rate_mb, updated_at FROM plugin_logging_loki_tenants ORDER BY environment_id LIMIT 1000`)
	if err != nil {
		return nil, fmt.Errorf("listing tenants: %w", err)
	}
	defer closeRows(rows)
	out := []Tenant{}
	for rows.Next() {
		var t Tenant
		if err := rows.Scan(&t.EnvironmentID, &t.RetentionDays, &t.IngestRateMB, &t.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scanning a tenant: %w", err)
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (d *db) putTenant(ctx context.Context, t Tenant) error {
	_, err := d.h.Exec(ctx, `INSERT INTO plugin_logging_loki_tenants (environment_id, retention_days, ingest_rate_mb, updated_at)
		VALUES (?, ?, ?, ?) ON CONFLICT (environment_id) DO UPDATE SET retention_days = excluded.retention_days,
		ingest_rate_mb = excluded.ingest_rate_mb, updated_at = excluded.updated_at`,
		t.EnvironmentID, t.RetentionDays, t.IngestRateMB, now())
	if err != nil {
		return fmt.Errorf("writing a tenant: %w", err)
	}
	return nil
}
