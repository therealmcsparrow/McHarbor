// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// argoSettingsStore owns `plugin_kubernetes_argocd`: one optional Argo CD API connection
// per cluster. The token is sealed with the host's encryption service and is write-only
// on the API, like the cluster's own kubeconfig and bearer token.
type argoSettingsStore struct {
	db  pluginDB
	enc pluginEncryption
}

// Sync paths an operator chooses between.
const (
	syncViaKubernetes = "kubernetes"
	syncViaArgoCD     = "argocd"
)

// Size caps on the write-only fields.
const (
	maxArgoTokenBytes = 8 << 10
	maxArgoCABytes    = 64 << 10
)

// ArgoSettings is what the API returns. It never carries the token or the CA bytes.
type ArgoSettings struct {
	ClusterID      string `json:"clusterId"`
	ServerURL      string `json:"serverUrl"`
	HasToken       bool   `json:"hasToken"`
	HasCACert      bool   `json:"hasCaCert"`
	DefaultSyncVia string `json:"defaultSyncVia"`
	UpdatedAt      string `json:"updatedAt,omitempty"`
}

// ArgoSettingsInput is the PUT body. A nil pointer leaves the stored value; an empty
// string clears it.
type ArgoSettingsInput struct {
	ServerURL      *string `json:"serverUrl"`
	APIToken       *string `json:"apiToken"`
	CACert         *string `json:"caCert"`
	DefaultSyncVia *string `json:"defaultSyncVia"`
}

// argoConnection is the decrypted half, held only for one Argo CD call.
type argoConnection struct {
	serverURL string
	token     string
	caCert    string
}

// errArgoSettingsInvalid wraps every refusal of a settings write; the wrapped text says
// which field, and never echoes the token.
var errArgoSettingsInvalid = errors.New("argo CD settings are invalid")

func (s *argoSettingsStore) ensureSchema(ctx context.Context) error {
	if _, err := s.db.Exec(ctx, `CREATE TABLE IF NOT EXISTS plugin_kubernetes_argocd (
		cluster_id       TEXT PRIMARY KEY,
		server_url       TEXT NOT NULL DEFAULT '',
		api_token        TEXT NOT NULL DEFAULT '',
		ca_cert          TEXT NOT NULL DEFAULT '',
		default_sync_via TEXT NOT NULL DEFAULT 'kubernetes',
		created_at       TEXT NOT NULL,
		updated_at       TEXT NOT NULL
	)`); err != nil {
		return fmt.Errorf("kubernetes: ensure argocd schema: %w", err)
	}
	return nil
}

// purgeOrphans drops the connection of a cluster that no longer exists, so a deleted
// cluster's sealed token does not outlive it.
func (s *argoSettingsStore) purgeOrphans(ctx context.Context) error {
	if _, err := s.db.Exec(ctx, `DELETE FROM plugin_kubernetes_argocd
		WHERE cluster_id NOT IN (SELECT id FROM plugin_kubernetes_clusters)`); err != nil {
		return fmt.Errorf("purging orphaned argocd settings: %w", err)
	}
	return nil
}

type argoRow struct {
	serverURL, token, caCert, via, updatedAt string
}

func (s *argoSettingsStore) row(ctx context.Context, clusterID string) (argoRow, bool, error) {
	rows, err := s.db.Query(ctx, `SELECT server_url, api_token, ca_cert, default_sync_via, updated_at
		FROM plugin_kubernetes_argocd WHERE cluster_id = ?`, clusterID)
	if err != nil {
		return argoRow{}, false, fmt.Errorf("reading argocd settings: %w", err)
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return argoRow{}, false, fmt.Errorf("reading argocd settings: %w", err)
		}
		return argoRow{}, false, nil
	}
	var r argoRow
	if err := rows.Scan(&r.serverURL, &r.token, &r.caCert, &r.via, &r.updatedAt); err != nil {
		return argoRow{}, false, fmt.Errorf("scanning argocd settings: %w", err)
	}
	return r, true, nil
}

// get returns the redacted settings; a cluster with none reads as "Kubernetes API only".
func (s *argoSettingsStore) get(ctx context.Context, clusterID string) (ArgoSettings, error) {
	r, found, err := s.row(ctx, clusterID)
	if err != nil {
		return ArgoSettings{}, err
	}
	out := ArgoSettings{ClusterID: clusterID, DefaultSyncVia: syncViaKubernetes}
	if !found {
		return out, nil
	}
	out.ServerURL = r.serverURL
	out.HasToken = r.token != ""
	out.HasCACert = r.caCert != ""
	out.UpdatedAt = r.updatedAt
	if r.via == syncViaArgoCD && out.HasToken {
		out.DefaultSyncVia = syncViaArgoCD
	}
	return out, nil
}

// connection returns the decrypted connection, or ok false when no token is stored.
func (s *argoSettingsStore) connection(ctx context.Context, clusterID string) (argoConnection, bool, error) {
	r, found, err := s.row(ctx, clusterID)
	if err != nil || !found || r.token == "" || r.serverURL == "" {
		return argoConnection{}, false, err
	}
	token, err := s.decrypt(r.token)
	if err != nil {
		return argoConnection{}, false, fmt.Errorf("decrypting argocd token: %w", err)
	}
	ca, err := s.decrypt(r.caCert)
	if err != nil {
		return argoConnection{}, false, fmt.Errorf("decrypting argocd ca cert: %w", err)
	}
	return argoConnection{serverURL: r.serverURL, token: token, caCert: ca}, true, nil
}

// put merges in over what is stored and validates the result as a whole.
func (s *argoSettingsStore) put(ctx context.Context, clusterID string, in ArgoSettingsInput) (ArgoSettings, error) {
	r, found, err := s.row(ctx, clusterID)
	if err != nil {
		return ArgoSettings{}, err
	}
	if !found {
		r.via = syncViaKubernetes
	}
	if in.ServerURL != nil {
		normalized, err := normalizeArgoURL(*in.ServerURL)
		if err != nil {
			return ArgoSettings{}, err
		}
		// A token is bound to the host it was issued for. Pointing the connection at another
		// host drops it, so a URL edit can never send the stored token somewhere new; a token
		// supplied in the same save is applied below.
		if r.token != "" && !sameArgoOrigin(r.serverURL, normalized) {
			r.token = ""
			if in.DefaultSyncVia == nil {
				r.via = syncViaKubernetes
			}
		}
		r.serverURL = normalized
	}
	if in.APIToken != nil {
		token := strings.TrimSpace(*in.APIToken)
		if err := validateArgoToken(token); err != nil {
			return ArgoSettings{}, err
		}
		if r.token, err = s.encrypt(token); err != nil {
			return ArgoSettings{}, fmt.Errorf("encrypting argocd token: %w", err)
		}
	}
	if in.CACert != nil {
		ca := strings.TrimSpace(*in.CACert)
		if err := validateArgoCA(ca); err != nil {
			return ArgoSettings{}, err
		}
		if r.caCert, err = s.encrypt(ca); err != nil {
			return ArgoSettings{}, fmt.Errorf("encrypting argocd ca cert: %w", err)
		}
	}
	if in.DefaultSyncVia != nil {
		switch *in.DefaultSyncVia {
		case syncViaKubernetes, syncViaArgoCD:
			r.via = *in.DefaultSyncVia
		default:
			return ArgoSettings{}, fmt.Errorf("%w: defaultSyncVia must be kubernetes or argocd", errArgoSettingsInvalid)
		}
	}
	if r.token != "" && r.serverURL == "" {
		return ArgoSettings{}, fmt.Errorf("%w: a token needs the Argo CD server URL", errArgoSettingsInvalid)
	}
	if r.via == syncViaArgoCD && r.token == "" {
		return ArgoSettings{}, fmt.Errorf("%w: syncing through Argo CD's API needs a token", errArgoSettingsInvalid)
	}

	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := s.db.Exec(ctx, `INSERT INTO plugin_kubernetes_argocd
		(cluster_id, server_url, api_token, ca_cert, default_sync_via, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(cluster_id) DO UPDATE SET server_url = excluded.server_url, api_token = excluded.api_token,
			ca_cert = excluded.ca_cert, default_sync_via = excluded.default_sync_via, updated_at = excluded.updated_at`,
		clusterID, r.serverURL, r.token, r.caCert, r.via, now, now); err != nil {
		return ArgoSettings{}, fmt.Errorf("saving argocd settings: %w", err)
	}
	return s.get(ctx, clusterID)
}

// remove deletes a cluster's Argo CD connection; removing none is not an error.
func (s *argoSettingsStore) remove(ctx context.Context, clusterID string) error {
	if _, err := s.db.Exec(ctx, `DELETE FROM plugin_kubernetes_argocd WHERE cluster_id = ?`, clusterID); err != nil {
		return fmt.Errorf("removing argocd settings: %w", err)
	}
	return nil
}

func (s *argoSettingsStore) encrypt(plain string) (string, error) {
	if plain == "" {
		return "", nil
	}
	if s.enc == nil {
		return "", errClusterEncryptionUnavailable
	}
	return s.enc.EncryptString(plain)
}

func (s *argoSettingsStore) decrypt(cipher string) (string, error) {
	if cipher == "" {
		return "", nil
	}
	if s.enc == nil {
		return "", errClusterEncryptionUnavailable
	}
	return s.enc.DecryptString(cipher)
}

// normalizeArgoURL accepts only an https URL with a host: no credentials, query or
// fragment. The operator sets it; nothing in a request can point the token elsewhere.
func normalizeArgoURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.Hostname() == "" || u.User != nil ||
		u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" {
		return "", fmt.Errorf("%w: the server URL must be an https URL with a host and no credentials, query or fragment", errArgoSettingsInvalid)
	}
	return strings.TrimRight(u.String(), "/"), nil
}

// sameArgoOrigin reports whether two normalized URLs share scheme, host and port. A path
// change (an Argo CD behind a prefix) keeps the token; anything else does not.
func sameArgoOrigin(a, b string) bool {
	ua, errA := url.Parse(a)
	ub, errB := url.Parse(b)
	if errA != nil || errB != nil || a == "" || b == "" {
		return false
	}
	return strings.EqualFold(ua.Scheme, ub.Scheme) && strings.EqualFold(ua.Host, ub.Host)
}

// validateArgoToken refuses a token that could not be one: too long, or carrying
// whitespace or control characters that would break the Authorization header.
func validateArgoToken(token string) error {
	if len(token) > maxArgoTokenBytes {
		return fmt.Errorf("%w: the token is longer than %d bytes", errArgoSettingsInvalid, maxArgoTokenBytes)
	}
	for _, r := range token {
		if r <= ' ' || r == 0x7f {
			return fmt.Errorf("%w: the token contains whitespace or a control character", errArgoSettingsInvalid)
		}
	}
	return nil
}

// validateArgoCA accepts an empty value or PEM that holds at least one certificate.
func validateArgoCA(ca string) error {
	if ca == "" {
		return nil
	}
	if len(ca) > maxArgoCABytes {
		return fmt.Errorf("%w: the CA certificate is longer than %d bytes", errArgoSettingsInvalid, maxArgoCABytes)
	}
	rest := []byte(ca)
	found := false
	for {
		var block *pem.Block
		block, rest = pem.Decode(rest)
		if block == nil {
			break
		}
		if block.Type != "CERTIFICATE" {
			continue
		}
		if _, err := x509.ParseCertificate(block.Bytes); err != nil {
			return fmt.Errorf("%w: the CA certificate does not parse", errArgoSettingsInvalid)
		}
		found = true
	}
	if !found {
		return fmt.Errorf("%w: the CA field holds no PEM certificate", errArgoSettingsInvalid)
	}
	return nil
}
