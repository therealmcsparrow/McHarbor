// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package updates

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/rs/xid"

	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

// webhookReplayWindow is how long a delivery id is remembered; older ids are pruned.
const webhookReplayWindow = 24 * time.Hour

// ErrWebhookNotFound reports an unknown webhook id.
var ErrWebhookNotFound = errors.New("update webhook not found")

// ErrWebhookEncryptionMissing reports that no encryption key is configured, so a secret cannot be stored.
var ErrWebhookEncryptionMissing = errors.New("the update webhook secret cannot be stored without encryption")

// Webhook is one inbound registry endpoint. The secret is never part of it.
type Webhook struct {
	ID                 string `json:"id"`
	Name               string `json:"name"`
	Kind               string `json:"kind"`
	Path               string `json:"path"`
	LastDeliveryAt     string `json:"lastDeliveryAt"`
	LastDeliveryStatus string `json:"lastDeliveryStatus"`
	CreatedAt          string `json:"createdAt"`
	UpdatedAt          string `json:"updatedAt"`
	// PolicyIDs and EnvironmentIDs scope what a delivery may check; empty means
	// every policy and every environment.
	PolicyIDs      []string `json:"policyIds"`
	EnvironmentIDs []string `json:"environmentIds"`
}

// WebhookSecret answers a create or a rotate: the plaintext secret appears here once.
type WebhookSecret struct {
	Webhook
	Secret string `json:"secret"`
}

// CreateWebhookInput is the body of a create request.
type CreateWebhookInput struct {
	Name           string   `json:"name"`
	Kind           string   `json:"kind"`
	PolicyIDs      []string `json:"policyIds,omitempty"`
	EnvironmentIDs []string `json:"environmentIds,omitempty"`
}

// WebhookScopeInput is the body of a scope update: the policies and environments a
// webhook may check, either list empty meaning no limit on that axis.
type WebhookScopeInput struct {
	PolicyIDs      []string `json:"policyIds"`
	EnvironmentIDs []string `json:"environmentIds"`
}

// WebhookAccepted answers a verified delivery.
type WebhookAccepted struct {
	Started int    `json:"started"`
	Reason  string `json:"reason,omitempty"`
}

// WebhookRequest is the part of an inbound request that authenticates it.
type WebhookRequest struct {
	Header http.Header
	Query  url.Values
}

// WebhookService stores the webhooks and their replay ledger.
type WebhookService struct {
	db  *sql.DB
	enc *encryption.Service
	now func() time.Time
}

// NewWebhookService builds the service; enc may be nil, which refuses to store a secret.
func NewWebhookService(database *sql.DB, enc *encryption.Service) *WebhookService {
	return &WebhookService{db: database, enc: enc, now: func() time.Time { return time.Now().UTC() }}
}

const webhookColumns = `id, name, kind, created_at, updated_at, last_delivery_at, last_delivery_status, policy_ids, environment_ids`

func webhookPath(id string) string { return "/api/webhooks/updates/" + id }

func scanWebhook(sc interface{ Scan(...any) error }) (Webhook, error) {
	var w Webhook
	var policies, envs string
	if err := sc.Scan(&w.ID, &w.Name, &w.Kind, &w.CreatedAt, &w.UpdatedAt, &w.LastDeliveryAt, &w.LastDeliveryStatus, &policies, &envs); err != nil {
		return w, fmt.Errorf("scanning update webhook: %w", err)
	}
	w.PolicyIDs, w.EnvironmentIDs = decodeScopeIDs(policies), decodeScopeIDs(envs)
	w.Path = webhookPath(w.ID)
	return w, nil
}

// maxWebhookScopeIDs bounds each scope list so a webhook row stays small.
const maxWebhookScopeIDs = 100

// ErrWebhookScopeInvalid reports a scope naming an unknown policy or environment, or too many ids.
var ErrWebhookScopeInvalid = errors.New("update webhook scope names an unknown policy or environment")

// decodeScopeIDs reads a stored id list; a malformed value reads as unscoped
// never as an error, because the column is written only by encodeScopeIDs.
func decodeScopeIDs(raw string) []string {
	var ids []string
	if err := json.Unmarshal([]byte(raw), &ids); err != nil || ids == nil {
		return []string{}
	}
	return ids
}

// encodeScopeIDs normalises ids (trimmed, unique, ordered as given) into the stored JSON.
func encodeScopeIDs(ids []string) (string, []string) {
	out := []string{}
	seen := map[string]bool{}
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	raw, err := json.Marshal(out)
	if err != nil {
		return "[]", []string{}
	}
	return string(raw), out
}

// validateScope checks that every id exists, so a typo cannot silently scope a
// webhook to nothing.
func (s *WebhookService) validateScope(ctx context.Context, query string, ids []string) error {
	if len(ids) > maxWebhookScopeIDs {
		return ErrWebhookScopeInvalid
	}
	for _, id := range ids { // bounded by maxWebhookScopeIDs
		var one int
		err := s.db.QueryRowContext(ctx, query, id).Scan(&one)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrWebhookScopeInvalid
		}
		if err != nil {
			return fmt.Errorf("checking update webhook scope: %w", err)
		}
	}
	return nil
}

// checkScope validates both lists of a scope and returns them normalised and encoded.
func (s *WebhookService) checkScope(ctx context.Context, policyIDs, envIDs []string) (policies, envs string, err error) {
	policies, p := encodeScopeIDs(policyIDs)
	envs, e := encodeScopeIDs(envIDs)
	if err := s.validateScope(ctx, `SELECT 1 FROM update_policies WHERE id = ? LIMIT 1`, p); err != nil {
		return "", "", err
	}
	if err := s.validateScope(ctx, `SELECT 1 FROM environments WHERE id = ? LIMIT 1`, e); err != nil {
		return "", "", err
	}
	return policies, envs, nil
}

// SetScope replaces the policies and environments a webhook may check.
func (s *WebhookService) SetScope(ctx context.Context, id string, in WebhookScopeInput) (*Webhook, error) {
	policies, envs, err := s.checkScope(ctx, in.PolicyIDs, in.EnvironmentIDs)
	if err != nil {
		return nil, err
	}
	res, err := s.db.ExecContext(ctx, `UPDATE update_webhooks SET policy_ids = ?, environment_ids = ?, updated_at = ? WHERE id = ?`,
		policies, envs, s.now().Format(time.RFC3339), id)
	if err != nil {
		return nil, fmt.Errorf("updating update webhook scope: %w", err)
	}
	if db.RowsAffected(res) == 0 {
		return nil, ErrWebhookNotFound
	}
	return s.get(ctx, id)
}

// List returns the configured webhooks, oldest first.
func (s *WebhookService) List(ctx context.Context) ([]Webhook, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+webhookColumns+` FROM update_webhooks ORDER BY created_at ASC LIMIT 1000`)
	if err != nil {
		return nil, fmt.Errorf("listing update webhooks: %w", err)
	}
	defer func() { closeutil.Report(rows.Close(), "rows") }()
	out := []Webhook{}
	for rows.Next() {
		w, err := scanWebhook(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

// mintSecret returns a fresh plaintext secret and its encrypted form.
func (s *WebhookService) mintSecret() (plain, stored string, err error) {
	if s.enc == nil {
		return "", "", ErrWebhookEncryptionMissing
	}
	plain, err = newUpdateWebhookSecret()
	if err != nil {
		return "", "", err
	}
	stored, err = s.enc.Encrypt(plain)
	if err != nil {
		return "", "", fmt.Errorf("encrypting update webhook secret: %w", err)
	}
	return plain, stored, nil
}

// Create stores a webhook and returns it with its plaintext secret, which no later call can produce.
func (s *WebhookService) Create(ctx context.Context, in CreateWebhookInput) (*WebhookSecret, error) {
	policies, envs, err := s.checkScope(ctx, in.PolicyIDs, in.EnvironmentIDs)
	if err != nil {
		return nil, err
	}
	plain, stored, err := s.mintSecret()
	if err != nil {
		return nil, err
	}
	now := s.now().Format(time.RFC3339)
	id := xid.New().String()
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO update_webhooks (id, name, kind, secret, created_at, updated_at, policy_ids, environment_ids) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		id, strings.TrimSpace(in.Name), in.Kind, stored, now, now, policies, envs); err != nil {
		return nil, fmt.Errorf("creating update webhook: %w", err)
	}
	w, err := s.get(ctx, id)
	if err != nil {
		return nil, err
	}
	return &WebhookSecret{Webhook: *w, Secret: plain}, nil
}

// Rotate replaces the secret; the old one stops authenticating at once.
func (s *WebhookService) Rotate(ctx context.Context, id string) (*WebhookSecret, error) {
	plain, stored, err := s.mintSecret()
	if err != nil {
		return nil, err
	}
	res, err := s.db.ExecContext(ctx, `UPDATE update_webhooks SET secret = ?, updated_at = ? WHERE id = ?`,
		stored, s.now().Format(time.RFC3339), id)
	if err != nil {
		return nil, fmt.Errorf("rotating update webhook secret: %w", err)
	}
	if db.RowsAffected(res) == 0 {
		return nil, ErrWebhookNotFound
	}
	w, err := s.get(ctx, id)
	if err != nil {
		return nil, err
	}
	return &WebhookSecret{Webhook: *w, Secret: plain}, nil
}

// Delete removes a webhook and, through the cascade, its replay ledger.
func (s *WebhookService) Delete(ctx context.Context, id string) (*Webhook, error) {
	w, err := s.get(ctx, id)
	if err != nil {
		return nil, err
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM update_webhooks WHERE id = ?`, id); err != nil {
		return nil, fmt.Errorf("deleting update webhook: %w", err)
	}
	return w, nil
}

func (s *WebhookService) get(ctx context.Context, id string) (*Webhook, error) {
	w, err := scanWebhook(s.db.QueryRowContext(ctx, `SELECT `+webhookColumns+` FROM update_webhooks WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrWebhookNotFound
	}
	if err != nil {
		return nil, err
	}
	return &w, nil
}

// Verify authenticates a delivery against id's decrypted secret; every refusal
// is ErrWebhookSignature or ErrWebhookNotFound, and only a verified delivery
// can reach Remember.
func (s *WebhookService) Verify(ctx context.Context, id string, body []byte, h WebhookRequest) (*Webhook, error) {
	var stored string
	err := s.db.QueryRowContext(ctx, `SELECT secret FROM update_webhooks WHERE id = ?`, id).Scan(&stored)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrWebhookNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("reading update webhook secret: %w", err)
	}
	w, err := s.get(ctx, id)
	if err != nil {
		return nil, err
	}
	if stored == "" || s.enc == nil {
		return nil, ErrWebhookSignature
	}
	plain := stored
	if encryption.IsEncrypted(plain) {
		if plain, err = s.enc.Decrypt(plain); err != nil {
			return nil, fmt.Errorf("decrypting update webhook secret: %w", err)
		}
	}
	if err := verifyUpdateWebhook(w.Kind, plain, body, h.Header, h.Query); err != nil {
		return nil, err
	}
	return w, nil
}

// Remember records a verified delivery id and prunes ids older than the replay
// window; ErrWebhookReplay means the id was already seen inside it.
func (s *WebhookService) Remember(ctx context.Context, id, delivery string) error {
	now := s.now()
	if _, err := s.db.ExecContext(ctx, `DELETE FROM update_webhook_deliveries WHERE created_at < ?`,
		now.Add(-webhookReplayWindow).Format(time.RFC3339)); err != nil {
		return fmt.Errorf("pruning update webhook deliveries: %w", err)
	}
	res, err := s.db.ExecContext(ctx,
		`INSERT OR IGNORE INTO update_webhook_deliveries (webhook_id, delivery_id, created_at) VALUES (?, ?, ?)`,
		id, delivery, now.Format(time.RFC3339))
	if err != nil {
		return fmt.Errorf("recording update webhook delivery: %w", err)
	}
	if db.RowsAffected(res) == 0 {
		return ErrWebhookReplay
	}
	return nil
}

// Touch records the outcome of the latest delivery for the management list.
func (s *WebhookService) Touch(ctx context.Context, id, status string) {
	if _, err := s.db.ExecContext(ctx, `UPDATE update_webhooks SET last_delivery_at = ?, last_delivery_status = ? WHERE id = ?`,
		s.now().Format(time.RFC3339), status, id); err != nil {
		// Best effort: the delivery already succeeded, and the list only shows this as a hint.
		return
	}
}
