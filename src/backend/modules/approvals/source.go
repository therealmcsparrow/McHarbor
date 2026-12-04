// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package approvals

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/rs/xid"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/plugincaps"
)

const (
	sourceKeyMax      = 128
	sourceTitleMax    = 200
	sourceSummaryMax  = 16 << 10
	sourceMaxItems    = 100
	sourceMaxAttempts = 10
	sourceMaxResponse = 1 << 20
	// sourcePullEvery bounds how often a queue read re-asks the plugins, so a polling page costs one
	// plugin call per interval rather than one per poll.
	sourcePullEvery = 15 * time.Second
	sourceCallLimit = 30 * time.Second
	defaultExpiry   = 1440
)

// Source states of a plugin-proposed request: its verdict is owed to the plugin while pending,
// in flight while delivering, and settled as delivered or, after repeated failures, failed.
const (
	sourcePending    = "pending"
	sourceDelivering = "delivering"
	sourceDelivered  = "delivered"
	sourceFailed     = "failed"
)

// SourceItem is one proposed action as a plugin's pending route lists it. Key is the plugin's
// own stable id for the proposal and Summary a JSON object, so nothing here is prose to translate.
type SourceItem struct {
	Key               string          `json:"key"`
	Title             string          `json:"title"`
	Summary           json.RawMessage `json:"summary"`
	EnvironmentID     string          `json:"environmentId"`
	RequesterID       string          `json:"requesterId"`
	RequesterName     string          `json:"requesterName"`
	RequiredApprovers int             `json:"requiredApprovers"`
	ExpiresInMinutes  int             `json:"expiresInMinutes"`
}

// HoldSource stores a plugin's proposal as a pending request, or returns the one already stored
// for the same plugin, subject and key so a repeated listing queues it once.
func (s *Service) HoldSource(ctx context.Context, plugin, subject string, it SourceItem) (*Request, bool, error) {
	it.Key, it.Title = strings.TrimSpace(it.Key), strings.TrimSpace(it.Title)
	if it.Key == "" || len(it.Key) > sourceKeyMax || len(it.Title) > sourceTitleMax || len(it.Summary) > sourceSummaryMax {
		return nil, false, ErrInvalidRule
	}
	existing, err := scanRequest(s.db.QueryRowContext(ctx, `SELECT `+requestColumns+` FROM approval_requests
		WHERE source_plugin = ? AND source_subject = ? AND source_key = ? LIMIT 1`, plugin, subject, it.Key))
	if err == nil {
		return existing, false, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, false, fmt.Errorf("checking plugin proposals: %w", err)
	}
	required := it.RequiredApprovers
	if required < 1 || required > 5 {
		required = 1
	}
	minutes := it.ExpiresInMinutes
	if minutes < 5 || minutes > 10080 {
		minutes = defaultExpiry
	}
	requesterID, requesterName := strings.TrimSpace(it.RequesterID), strings.TrimSpace(it.RequesterName)
	if requesterID == "" || len(requesterID) > sourceKeyMax {
		requesterID = "plugin:" + plugin
	}
	if requesterName == "" || len(requesterName) > sourceTitleMax {
		requesterName = plugin
	}
	var env any
	if it.EnvironmentID != "" {
		env = it.EnvironmentID
	}
	id, now := xid.New().String(), s.stamp()
	expires := s.now().UTC().Add(time.Duration(minutes) * time.Minute).Format(time.RFC3339)
	if _, err := s.db.ExecContext(ctx, `INSERT INTO approval_requests (id, category, requester_id, requester_name,
		environment_id, method, path, route_pattern, resource_name, body_redacted, body_encrypted, status,
		required_approvers, approvals_count, approver_permission, expires_at, created_at, updated_at,
		source_plugin, source_subject, source_key, source_state)
		VALUES (?, ?, ?, ?, ?, 'PLUGIN', ?, '', ?, ?, '', ?, ?, 0, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, "plugin."+subject, requesterID, requesterName, env, "plugin:"+plugin+"/"+subject+"/"+it.Key, it.Title,
		redactBody(it.Summary), StatusPending, required, "approvals.decide", expires, now, now,
		plugin, subject, it.Key, sourcePending); err != nil {
		return nil, false, fmt.Errorf("holding plugin proposal: %w", err)
	}
	req, err := s.Get(ctx, id)
	return req, true, err
}

// claimSourceOutcomes moves every decided plugin request whose verdict is still owed into the
// delivering state, atomically, so two readers of the queue never tell a plugin the same verdict twice.
func (s *Service) claimSourceOutcomes(ctx context.Context) ([]*Request, error) {
	if err := s.SweepExpired(ctx); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id FROM approval_requests
		WHERE source_plugin <> '' AND source_state = ? AND status IN (?, ?, ?, ?) ORDER BY created_at LIMIT 100`,
		sourcePending, StatusApproved, StatusDenied, StatusExpired, StatusCancelled)
	if err != nil {
		return nil, fmt.Errorf("listing owed plugin verdicts: %w", err)
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			db.CloseRows(rows)
			return nil, fmt.Errorf("scanning owed plugin verdict: %w", err)
		}
		ids = append(ids, id)
	}
	rowsErr := rows.Err()
	db.CloseRows(rows)
	if rowsErr != nil {
		return nil, fmt.Errorf("reading owed plugin verdicts: %w", rowsErr)
	}
	var out []*Request
	for _, id := range ids {
		res, err := s.db.ExecContext(ctx, `UPDATE approval_requests SET source_state = ?, updated_at = ?
			WHERE id = ? AND source_state = ?`, sourceDelivering, s.stamp(), id, sourcePending)
		if err != nil {
			return nil, fmt.Errorf("claiming plugin verdict: %w", err)
		}
		if db.RowsAffected(res) == 0 {
			continue
		}
		req, err := s.Get(ctx, id)
		if err != nil {
			return nil, err
		}
		out = append(out, req)
	}
	return out, nil
}

// sourceResult is how one delivery of a verdict ended. A refusal for lack of permission is not
// counted as an attempt, because it says who asked, not that the plugin cannot take the verdict.
type sourceResult struct {
	delivered bool
	status    int
	code      string
	refused   bool
}

// finishSource records a delivery: a delivered approval is executed, the rest keep their status,
// and a failure returns the verdict to pending until sourceMaxAttempts is spent.
func (s *Service) finishSource(ctx context.Context, req *Request, res sourceResult) error {
	now := s.stamp()
	if res.delivered {
		if req.Status == StatusApproved {
			_, err := s.db.ExecContext(ctx, `UPDATE approval_requests SET source_state = ?, status = ?, executed_at = ?,
				result_status = ?, result_code = ?, updated_at = ? WHERE id = ?`,
				sourceDelivered, StatusExecuted, now, res.status, res.code, now, req.ID)
			return wrapFinish(err)
		}
		_, err := s.db.ExecContext(ctx, `UPDATE approval_requests SET source_state = ?, updated_at = ? WHERE id = ?`,
			sourceDelivered, now, req.ID)
		return wrapFinish(err)
	}
	attempts := 1
	if res.refused {
		attempts = 0
	}
	_, err := s.db.ExecContext(ctx, `UPDATE approval_requests SET source_attempts = source_attempts + ?,
		source_state = CASE WHEN source_attempts + ? >= ? THEN ? ELSE ? END, result_status = ?, result_code = ?, updated_at = ?
		WHERE id = ?`, attempts, attempts, sourceMaxAttempts, sourceFailed, sourcePending, res.status, res.code, now, req.ID)
	return wrapFinish(err)
}

func wrapFinish(err error) error {
	if err != nil {
		return fmt.Errorf("recording plugin verdict delivery: %w", err)
	}
	return nil
}

// PluginRouteServer is the live plugin router, which serves only plugin routes.
type PluginRouteServer interface {
	ServeHTTP(w http.ResponseWriter, r *http.Request)
}

// Sources reaches every loaded plugin's approval-source routes in-process as the person reading
// the queue or deciding, so each plugin's own gate judges the call as it would a browser's.
type Sources struct {
	svc     *Service
	plugins PluginRouteServer
	decls   func() []plugincaps.Capability
	logger  *slog.Logger

	mu     sync.Mutex
	pulled time.Time
}

// NewSources builds Sources over the plugin router and the declaration lookup; either may be nil.
func NewSources(svc *Service, plugins PluginRouteServer, decls func() []plugincaps.Capability, logger *slog.Logger) *Sources {
	if logger == nil {
		logger = slog.Default()
	}
	return &Sources{svc: svc, plugins: plugins, decls: decls, logger: logger}
}

// Pull lists each plugin's proposals and queues the new ones, returning those it created so the
// caller can audit and announce them. It runs at most once per sourcePullEvery, and a plugin that
// refuses the caller is skipped, since a reader without approvals.view is not who it is for.
func (y *Sources) Pull(ctx context.Context, user *auth.User) []*Request {
	if y == nil || y.decls == nil || y.plugins == nil || user == nil {
		return nil
	}
	decls := y.decls()
	if len(decls) == 0 {
		return nil
	}
	y.mu.Lock()
	if time.Since(y.pulled) < sourcePullEvery {
		y.mu.Unlock()
		return nil
	}
	y.pulled = time.Now()
	y.mu.Unlock()

	var created []*Request
	for _, decl := range decls {
		var out struct {
			Items []SourceItem `json:"items"`
		}
		if status, err := y.call(ctx, decl, "pending", user, nil, &out); err != nil {
			if status != http.StatusForbidden && status != http.StatusUnauthorized {
				y.logger.Warn("approvals: reading a plugin's proposals", "plugin", decl.Plugin, "error", err)
			}
			continue
		}
		for i, it := range out.Items {
			if i >= sourceMaxItems {
				break
			}
			req, made, err := y.svc.HoldSource(ctx, decl.Plugin, decl.SubjectType, it)
			if err != nil {
				y.logger.Warn("approvals: holding a plugin proposal", "plugin", decl.Plugin, "error", err)
				continue
			}
			if made {
				created = append(created, req)
			}
		}
	}
	return created
}

// Deliver tells each plugin the verdict on its decided proposals. The caller must hold
// approvals.decide, which is the key the plugin's decided route requires.
func (y *Sources) Deliver(ctx context.Context, user *auth.User) {
	if y == nil || y.decls == nil || y.plugins == nil || user == nil {
		return
	}
	owed, err := y.svc.claimSourceOutcomes(ctx)
	if err != nil {
		y.logger.Warn("approvals: reading owed plugin verdicts", "error", err)
		return
	}
	for _, req := range owed {
		res := y.deliverOne(ctx, req, user)
		if err := y.svc.finishSource(ctx, req, res); err != nil {
			y.logger.Warn("approvals: recording a plugin verdict", "request", req.ID, "error", err)
		}
	}
}

func (y *Sources) deliverOne(ctx context.Context, req *Request, user *auth.User) sourceResult {
	for _, decl := range y.decls() {
		if decl.Plugin != req.SourcePlugin || decl.SubjectType != req.SourceSubject {
			continue
		}
		body, err := json.Marshal(map[string]string{"key": req.sourceKey, "requestId": req.ID, "decision": req.Status})
		if err != nil {
			return sourceResult{}
		}
		status, err := y.call(ctx, decl, "decided", user, body, nil)
		if err != nil {
			y.logger.Warn("approvals: delivering a verdict to a plugin", "plugin", decl.Plugin, "request", req.ID, "error", err)
			return sourceResult{status: status, code: codeOf(status), refused: status == http.StatusForbidden || status == http.StatusUnauthorized}
		}
		return sourceResult{delivered: true, status: status}
	}
	return sourceResult{code: "plugin_unavailable"}
}

func codeOf(status int) string {
	return fmt.Sprintf("http_%d", status)
}

// call serves one declared route the way the /api mount would hand it to the plugin router and
// returns the HTTP status with an error for anything but a successful envelope.
func (y *Sources) call(ctx context.Context, decl plugincaps.Capability, route string, user *auth.User, body []byte, into any) (int, error) {
	path := decl.Routes[route]
	method := plugincaps.ApprovalSourceRoutes[route]
	ctx, cancel := context.WithTimeout(ctx, sourceCallLimit)
	defer cancel()
	ctx = context.WithValue(ctx, auth.UserContextKey, user)
	rctx := chi.NewRouteContext()
	rctx.RoutePath = strings.TrimPrefix(path, "/api")
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	req, err := http.NewRequestWithContext(ctx, method, path, bytes.NewReader(body))
	if err != nil {
		return 0, fmt.Errorf("building the %s approval request: %w", decl.Plugin, err)
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := newCaptureWriter()
	y.plugins.ServeHTTP(rec, req)
	if rec.body.Len() > sourceMaxResponse {
		return rec.status, fmt.Errorf("%s answered its %s route with more than %d bytes", decl.Plugin, route, sourceMaxResponse)
	}
	var env struct {
		Success bool            `json:"success"`
		Data    json.RawMessage `json:"data"`
		Code    string          `json:"code"`
	}
	if err := json.Unmarshal(rec.body.Bytes(), &env); err != nil || rec.status >= http.StatusBadRequest || !env.Success {
		return rec.status, fmt.Errorf("%s refused its %s route (%d) %s", decl.Plugin, route, rec.status, env.Code)
	}
	if into != nil && len(env.Data) > 0 {
		if err := json.Unmarshal(env.Data, into); err != nil {
			return rec.status, fmt.Errorf("%s answered its %s route with an unreadable body: %w", decl.Plugin, route, err)
		}
	}
	return rec.status, nil
}
