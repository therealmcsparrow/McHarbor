// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package rbac

import (
	"context"
	"log/slog"
	"net/http"
	"sync"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
)

// ActionBreakGlassDenyOverridden is the audit action written each time an open
// break-glass session sets a live per-user deny override aside.
const ActionBreakGlassDenyOverridden = "break_glass.deny_overridden"

// BreakGlassOverride describes one per-user deny that an open break-glass session
// set aside: the deny row, the session, and the check it would have refused.
type BreakGlassOverride struct {
	UserID        string
	Permission    Permission
	EnvironmentID string
	StackName     string
	DenyID        string
	SessionID     string
}

// BreakGlassOverrideHook records a BreakGlassOverride. r is nil when the check ran
// in a handler or service with only a context. Best-effort: panics are recovered.
type BreakGlassOverrideHook func(ctx context.Context, r *http.Request, o BreakGlassOverride)

// WithBreakGlassOverrideHook installs the hook that records a deny set aside by
// break-glass; nil records nothing.
func WithBreakGlassOverrideHook(h BreakGlassOverrideHook) ServiceOption {
	return func(s *Service) { s.breakGlassOverride = h }
}

// DefaultBreakGlassOverrideHook writes one warning audit row per deny set aside, unthrottled.
// Within one HTTP request the override memo collapses repeats to one row per permission and deny.
func DefaultBreakGlassOverrideHook(auditLog *audit.Logger) BreakGlassOverrideHook {
	return func(ctx context.Context, r *http.Request, o BreakGlassOverride) {
		if auditLog == nil {
			return
		}
		details := "permission=" + string(o.Permission) + " deny_id=" + o.DenyID + " break_glass_session=" + o.SessionID
		if o.StackName != "" {
			details += " stack=" + o.StackName
		}
		username := ""
		if r != nil {
			details += " method=" + r.Method + " path=" + r.URL.Path
		}
		if u := auth.UserFromContext(ctx); u != nil && u.ID == o.UserID {
			username = u.Username
		}
		entry := audit.Entry{
			Action:        ActionBreakGlassDenyOverridden,
			Severity:      "warning",
			EntityType:    "user",
			EntityID:      o.UserID,
			EntityName:    username,
			EnvironmentID: o.EnvironmentID,
			Details:       details,
		}
		if r != nil {
			auditLog.LogWithUser(r, o.UserID, username, entry)
			return
		}
		if err := auditLog.RecordContext(ctx, o.UserID, username, entry); err != nil {
			slog.ErrorContext(ctx, "rbac: recording a deny set aside by break-glass", "user", o.UserID, "permission", o.Permission, "error", err)
		}
	}
}

// overrideDeniedFor is the one per-user deny decision: a live deny row refuses req,
// unless the user holds an open break-glass session, which sets it aside. Break-glass
// is session-only, so a request made with an API key, or background work acting as the user
// (req.Unattended), is still refused. When record is set a set-aside deny runs the audit hook;
// Explain passes false.
func (s *Service) overrideDeniedFor(ctx context.Context, r *http.Request, req AuthzRequest, record bool) (bool, error) {
	if s == nil || s.db == nil || req.UserID == "" || req.UserID == "system" || req.UserID == "__legacy_owner__" {
		return false, nil
	}
	denyID, err := s.matchOverrideID(ctx, req, "deny")
	if err != nil || denyID == "" {
		return false, err
	}
	if req.APIKey != nil || req.Unattended {
		return true, nil
	}
	sessionID, err := s.breakGlassSessionID(ctx, req.UserID)
	if err != nil {
		return false, err
	}
	if sessionID == "" {
		return true, nil
	}
	if record && overrideMemoFirst(ctx, req.Permission, denyID) {
		s.recordBreakGlassOverride(ctx, r, BreakGlassOverride{
			UserID: req.UserID, Permission: req.Permission, EnvironmentID: req.EnvironmentID,
			StackName: req.StackName, DenyID: denyID, SessionID: sessionID,
		})
	}
	return false, nil
}

func (s *Service) recordBreakGlassOverride(ctx context.Context, r *http.Request, o BreakGlassOverride) {
	hook := s.breakGlassOverride
	if hook == nil {
		return
	}
	defer func() {
		if rec := recover(); rec != nil {
			slog.Error("break-glass override hook panic", "panic", rec, "permission", o.Permission)
		}
	}()
	hook(ctx, r, o)
}

// overrideMemo remembers which permission and deny pairs one HTTP request has already
// audited as set aside, so the approval gate, the route gate and a handler helper that
// all read the same deny write one row between them.
type overrideMemo struct {
	mu   sync.Mutex
	seen map[string]bool
}

type overrideMemoKey struct{}

// WithOverrideMemo returns ctx carrying a fresh per-request override memo.
func WithOverrideMemo(ctx context.Context) context.Context {
	return context.WithValue(ctx, overrideMemoKey{}, &overrideMemo{seen: map[string]bool{}})
}

// OverrideMemoMiddleware gives every request its own override memo; the root router
// mounts it once, so each HTTP request audits a deny break-glass sets aside once.
func OverrideMemoMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(WithOverrideMemo(r.Context())))
	})
}

// overrideMemoFirst reports whether this is the first time the request in ctx sets aside
// denyID for perm. A context without a memo (a background call) is always first.
func overrideMemoFirst(ctx context.Context, perm Permission, denyID string) bool {
	m, ok := ctx.Value(overrideMemoKey{}).(*overrideMemo)
	if !ok || m == nil {
		return true
	}
	key := string(perm) + "|" + denyID
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.seen[key] {
		return false
	}
	m.seen[key] = true
	return true
}
