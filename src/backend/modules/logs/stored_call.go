// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package logs

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/auth"
)

// maxPluginResponse bounds what one capability route may answer with: a page of 1000 lines of
// at most 16 KiB each, plus labels, fits well inside it.
const maxPluginResponse = 32 << 20

// pluginRouteServer is the live plugin router, which serves only plugin routes.
type pluginRouteServer interface {
	ServeHTTP(w http.ResponseWriter, r *http.Request)
}

// pluginRefusal is a capability route answering with a failure envelope. Status and Code are the
// plugin's own, so the host can tell a permission refusal from a bad request from an outage.
type pluginRefusal struct {
	Plugin  string
	Status  int
	Code    string
	Message string
}

// Error names the plugin and its own message for the server log and the redacted detail.
func (e *pluginRefusal) Error() string {
	return fmt.Sprintf("%s answered %d %s: %s", e.Plugin, e.Status, e.Code, e.Message)
}

// errPluginRouterMissing is a call made before the plugin router is wired.
var errPluginRouterMissing = errors.New("the plugin router is not wired")

// pluginEnvelope is the envelope every plugin route answers with.
type pluginEnvelope struct {
	Success bool            `json:"success"`
	Data    json.RawMessage `json:"data"`
	Code    string          `json:"code"`
	Error   string          `json:"error"`
}

// limitedRecorder is a ResponseWriter that keeps at most maxPluginResponse bytes.
type limitedRecorder struct {
	header   http.Header
	status   int
	body     bytes.Buffer
	overflow bool
}

func (l *limitedRecorder) Header() http.Header { return l.header }

func (l *limitedRecorder) WriteHeader(status int) {
	if l.status == 0 {
		l.status = status
	}
}

func (l *limitedRecorder) Write(p []byte) (int, error) {
	if l.status == 0 {
		l.status = http.StatusOK
	}
	if l.body.Len()+len(p) > maxPluginResponse {
		l.overflow = true
		return len(p), nil
	}
	return l.body.Write(p)
}

// callPlugin serves one capability route the way the /api mount would hand it to the plugin
// router: route path relative to /api, the environment as ?env=, and the requester as the
// authenticated user, so the plugin's own requires_permission is checked against that person.
func callPlugin(ctx context.Context, plugins pluginRouteServer, plugin string, user *auth.User, method, path, envID string, query url.Values, body []byte, into any) error {
	if plugins == nil {
		return errPluginRouterMissing
	}
	if user == nil || user.ID == "" {
		return fmt.Errorf("%s: a capability call needs the requester", plugin)
	}
	ctx = context.WithValue(ctx, auth.UserContextKey, user)
	rctx := chi.NewRouteContext()
	rctx.RoutePath = strings.TrimPrefix(path, "/api")
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	q := url.Values{}
	for k, v := range query {
		q[k] = v
	}
	q.Set("env", envID)
	req, err := http.NewRequestWithContext(ctx, method, path+"?"+q.Encode(), bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("building the %s request: %w", plugin, err)
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := &limitedRecorder{header: http.Header{}}
	plugins.ServeHTTP(rec, req)
	if rec.status == 0 {
		rec.status = http.StatusOK
	}
	if rec.overflow {
		return fmt.Errorf("%s answered %s %s with more than %d bytes", plugin, method, path, maxPluginResponse)
	}
	var env pluginEnvelope
	if err := json.Unmarshal(rec.body.Bytes(), &env); err != nil || rec.status >= http.StatusBadRequest || !env.Success {
		refusal := &pluginRefusal{Plugin: plugin, Status: rec.status, Code: env.Code, Message: env.Error}
		if refusal.Status < http.StatusBadRequest {
			refusal.Status = http.StatusBadGateway
		}
		return refusal
	}
	if into == nil || len(env.Data) == 0 {
		return nil
	}
	if err := json.Unmarshal(env.Data, into); err != nil {
		return fmt.Errorf("%s answered %s %s with an unreadable body: %w", plugin, method, path, err)
	}
	return nil
}
