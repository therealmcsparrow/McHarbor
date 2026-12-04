// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package maintenance

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/plugincaps"
	"github.com/therealmcsparrow/mcharbor/core/redact"
)

const (
	planTimeout  = 90 * time.Second
	drainTimeout = 10 * time.Minute
	// restoreTimeout bounds one plugin's restore so a hung plugin cannot hold an exit for long.
	restoreTimeout = 2 * time.Minute
	// maxDrainResponse bounds what one drain route may answer with.
	maxDrainResponse = 1 << 20
)

// PluginRouteServer is the live plugin router, which serves only plugin routes.
type PluginRouteServer interface {
	ServeHTTP(w http.ResponseWriter, r *http.Request)
}

// Drainer reaches every loaded plugin's maintenance-drain routes in-process as the operator
// who asked, so each plugin's own permission middleware judges the call as it would a browser's.
type Drainer struct {
	plugins PluginRouteServer
	decls   func() []plugincaps.Capability
}

// NewDrainer builds a Drainer over the plugin router and the declaration lookup; either may be nil.
func NewDrainer(plugins PluginRouteServer, decls func() []plugincaps.Capability) *Drainer {
	return &Drainer{plugins: plugins, decls: decls}
}

// Available reports whether any loaded plugin declares a maintenance-drain.
func (d *Drainer) Available() bool {
	return d != nil && d.decls != nil && len(d.decls()) > 0
}

// Plan asks every declaring plugin what it would move off envID. One plugin failing to answer
// is recorded on its own entry and never hides another plugin's plan.
func (d *Drainer) Plan(ctx context.Context, envID string, user *auth.User) DrainPlan {
	plan := DrainPlan{Subjects: []SubjectPlan{}}
	if d == nil || d.decls == nil {
		return plan
	}
	for _, decl := range d.decls() {
		sp := SubjectPlan{SubjectType: decl.SubjectType, Plugin: decl.Plugin, LabelKey: decl.LabelKey, LabelNS: decl.LabelNS, Items: []DrainItem{}}
		callCtx, cancel := context.WithTimeout(ctx, planTimeout)
		var out struct {
			Items []DrainItem `json:"items"`
		}
		if err := d.call(callCtx, decl, http.MethodGet, decl.Routes["plan"], envID, user, nil, &out); err != nil {
			sp.Error = redact.ErrorDetail(err.Error())
		} else if out.Items != nil {
			sp.Items = out.Items
		}
		cancel()
		plan.Subjects = append(plan.Subjects, sp)
	}
	return plan
}

// Run drains envID through every declaring plugin, one after another, and reports what moved
// and what did not.
func (d *Drainer) Run(ctx context.Context, envID string, user *auth.User) DrainReport {
	report := DrainReport{RanAt: time.Now().UTC().Format(time.RFC3339), Subjects: []SubjectResult{}}
	if d == nil || d.decls == nil {
		return report
	}
	for _, decl := range d.decls() {
		res := SubjectResult{SubjectType: decl.SubjectType, Plugin: decl.Plugin, LabelKey: decl.LabelKey, LabelNS: decl.LabelNS, Moved: []MovedItem{}, Failed: []FailedItem{}}
		callCtx, cancel := context.WithTimeout(ctx, drainTimeout)
		var out struct {
			Moved  []MovedItem  `json:"moved"`
			Failed []FailedItem `json:"failed"`
		}
		if err := d.call(callCtx, decl, http.MethodPost, decl.Routes["drain"], envID, user, []byte("{}"), &out); err != nil {
			res.Error = redact.ErrorDetail(err.Error())
		} else {
			if out.Moved != nil {
				res.Moved = out.Moved
			}
			if out.Failed != nil {
				res.Failed = out.Failed
			}
		}
		cancel()
		report.Subjects = append(report.Subjects, res)
	}
	return report
}

// Restore undoes a drain on envID through every declaring plugin that names a restore route.
// A plugin that failed is recorded on its own entry; nothing here stops the caller from going on.
func (d *Drainer) Restore(ctx context.Context, envID string, user *auth.User) DrainReport {
	report := DrainReport{RanAt: time.Now().UTC().Format(time.RFC3339), Subjects: []SubjectResult{}}
	if d == nil || d.decls == nil {
		return report
	}
	for _, decl := range d.decls() {
		path := decl.Routes["restore"]
		if path == "" {
			continue
		}
		res := SubjectResult{SubjectType: decl.SubjectType, Plugin: decl.Plugin, LabelKey: decl.LabelKey, LabelNS: decl.LabelNS, Moved: []MovedItem{}, Failed: []FailedItem{}}
		callCtx, cancel := context.WithTimeout(ctx, restoreTimeout)
		var out struct {
			Moved  []MovedItem  `json:"moved"`
			Failed []FailedItem `json:"failed"`
		}
		if err := d.call(callCtx, decl, http.MethodPost, path, envID, user, []byte("{}"), &out); err != nil {
			res.Error = redact.ErrorDetail(err.Error())
		} else {
			if out.Moved != nil {
				res.Moved = out.Moved
			}
			if out.Failed != nil {
				res.Failed = out.Failed
			}
		}
		cancel()
		report.Subjects = append(report.Subjects, res)
	}
	return report
}

// RestoreAuditEntry is the audit row for the restore an exit ran, warning when any plugin failed.
func RestoreAuditEntry(st State) audit.Entry {
	severity := "info"
	if st.RestoreReport.Failures() > 0 {
		severity = "warning"
	}
	return audit.Entry{
		Action: "maintenance_restore", Severity: severity, EntityType: "environment",
		EntityID: st.EnvironmentID, EntityName: st.EnvironmentName, EnvironmentID: st.EnvironmentID,
		Details: fmt.Sprintf("Maintenance restore on exit: restored %d, %d could not be restored", st.RestoreReport.Moves(), st.RestoreReport.Failures()),
	}
}

// Failures counts the items and subjects a report could not move, for the audit line.
func (r DrainReport) Failures() int {
	n := 0
	for _, s := range r.Subjects {
		n += len(s.Failed)
		if s.Error != "" {
			n++
		}
	}
	return n
}

// Moves counts the items a report moved.
func (r DrainReport) Moves() int {
	n := 0
	for _, s := range r.Subjects {
		n += len(s.Moved)
	}
	return n
}

// drainResponse is a bounded in-memory response, so a plugin cannot make a drain hold more
// than it will ever read.
type drainResponse struct {
	header   http.Header
	status   int
	body     bytes.Buffer
	overflow bool
}

func (d *drainResponse) Header() http.Header { return d.header }

func (d *drainResponse) WriteHeader(status int) {
	if d.status == 0 {
		d.status = status
	}
}

func (d *drainResponse) Write(p []byte) (int, error) {
	if d.status == 0 {
		d.status = http.StatusOK
	}
	if d.body.Len()+len(p) > maxDrainResponse {
		d.overflow = true
		return len(p), nil
	}
	return d.body.Write(p)
}

// drainEnvelope is the envelope every plugin route answers with.
type drainEnvelope struct {
	Success bool            `json:"success"`
	Data    json.RawMessage `json:"data"`
	Code    string          `json:"code"`
	Error   string          `json:"error"`
}

// call serves one drain route the way the /api mount would hand it to the plugin router:
// route path relative to /api, the environment as ?env=, and the operator as the authenticated user.
func (d *Drainer) call(ctx context.Context, decl plugincaps.Capability, method, path, envID string, user *auth.User, body []byte, into any) error {
	if d.plugins == nil {
		return fmt.Errorf("%s: the plugin router is not wired", decl.Plugin)
	}
	if user == nil || user.ID == "" {
		return fmt.Errorf("%s: a drain call needs the requesting operator", decl.Plugin)
	}
	ctx = context.WithValue(ctx, auth.UserContextKey, user)
	rctx := chi.NewRouteContext()
	rctx.RoutePath = strings.TrimPrefix(path, "/api")
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	target := path + "?" + url.Values{"env": {envID}}.Encode()
	req, err := http.NewRequestWithContext(ctx, method, target, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("building the %s drain request: %w", decl.Plugin, err)
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := &drainResponse{header: http.Header{}}
	d.plugins.ServeHTTP(rec, req)
	if rec.status == 0 {
		rec.status = http.StatusOK
	}
	if rec.overflow {
		return fmt.Errorf("%s answered its drain route with more than %d bytes", decl.Plugin, maxDrainResponse)
	}
	raw := rec.body.Bytes()
	var env drainEnvelope
	if err := json.Unmarshal(raw, &env); err != nil || rec.status >= http.StatusBadRequest || !env.Success {
		detail := strings.TrimSpace(env.Code + " " + env.Error)
		if detail == "" {
			detail = strings.TrimSpace(string(raw))
		}
		return fmt.Errorf("%s refused its %s drain route (%d): %s", decl.Plugin, method, rec.status, detail)
	}
	if into == nil || len(env.Data) == 0 {
		return nil
	}
	if err := json.Unmarshal(env.Data, into); err != nil {
		return fmt.Errorf("%s answered its drain route with an unreadable body: %w", decl.Plugin, err)
	}
	return nil
}
