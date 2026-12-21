// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package approvals

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/response"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

type replayKey struct{}

// withReplay marks a context as the replay of an approved request, which is the
// only way a guarded request passes the gate while its rule is enabled.
func withReplay(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, replayKey{}, id)
}

func replayID(ctx context.Context) string {
	id, _ := ctx.Value(replayKey{}).(string)
	return id
}

// PermissionChecker is the part of the RBAC service the gate needs. RouteDecision
// is the environment-scoped route gate itself, policies and per-user denies included;
// StackRouteDecision answers the stack gate's question the same way, and
// RouteDecisionAny the any-of gate's, where a deny on any listed key refuses.
type PermissionChecker interface {
	RouteDecision(r *http.Request, userID, envID string, perm rbac.Permission) (bool, error)
	RouteDecisionAny(r *http.Request, userID, envID string, perms ...rbac.Permission) (bool, error)
	StackRouteDecision(r *http.Request, userID, envID, stackName string, perm rbac.Permission) (bool, error)
}

// pluginAwareChecker is the checker the module wires in: the RBAC service for host routes and
// the shared plugin route decider for plugin routes.
type pluginAwareChecker struct {
	PermissionChecker
	router.PluginRouteDecider
}

// Gate is the protected-router middleware that holds destructive requests.
type Gate struct {
	svc    *Service
	rbac   PermissionChecker
	audit  *audit.Logger
	logger *slog.Logger
	notify func(req *Request)
}

// NewGate builds the gate; notify is optional and tells approvers a request waits.
func NewGate(svc *Service, checker PermissionChecker, auditLog *audit.Logger, logger *slog.Logger, notify func(*Request)) *Gate {
	if logger == nil {
		logger = slog.Default()
	}
	return &Gate{svc: svc, rbac: checker, audit: auditLog, logger: logger, notify: notify}
}

// Middleware holds a guarded request when a rule applies and the caller would
// otherwise be allowed through, answering 202 with the approval id instead of
// running the handler. With no rule it is a pass-through, which is the default.
func (g *Gate) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			next.ServeHTTP(w, r)
			return
		}
		route, params := matchRoute(r.Method, strings.TrimPrefix(r.URL.Path, "/api"))
		if route == nil {
			route, params = pluginRoute(r)
		}
		if route == nil || replayID(r.Context()) != "" {
			next.ServeHTTP(w, r)
			return
		}
		user := auth.UserFromContext(r.Context())
		if user == nil || user.ID == "system" {
			next.ServeHTTP(w, r)
			return
		}
		env := response.ParseEnvID(r)
		rule, err := g.svc.RuleFor(r.Context(), route.Category, env)
		if err != nil {
			g.logger.Error("approvals: resolving rule", "error", err, "category", route.Category)
			response.InternalErrorCause(w, r, i18n.ErrInternalServer, err)
			return
		}
		if rule == nil {
			next.ServeHTTP(w, r)
			return
		}
		allowed, err := g.callerMayRun(r, user.ID, env, route, params)
		if err != nil {
			g.logger.Error("approvals: permission check", "error", err, "category", route.Category)
			response.InternalErrorCause(w, r, i18n.ErrInternalServer, err)
			return
		}
		if !allowed {
			next.ServeHTTP(w, r)
			return
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		if route.SkipWhenDryRun && bodyDryRun(body) {
			next.ServeHTTP(w, r)
			return
		}
		g.hold(w, r, user, env, rule, route, params, body)
	})
}

// callerMayRun mirrors the route's own gate (a plugin route's is DecidePluginRoute, so a policy
// bound to a plugin resource type applies here, not only at replay): a caller it would refuse is sent
// on to that refusal rather than queued, so an approval can never widen access.
func (g *Gate) callerMayRun(r *http.Request, userID, env string, route *guardedRoute, params map[string]string) (bool, error) {
	if route.PluginPattern == "" {
		r = asMatchedRoute(r, route, params)
	}
	// A host route that lists several keys is an any-of gate: a deny on any one closes it.
	if len(route.Perms) > 1 && route.PluginPattern == "" && route.StackParam == "" {
		return g.rbac.RouteDecisionAny(r, userID, env, route.Perms...)
	}
	for _, perm := range route.Perms {
		var ok bool
		var err error
		if decider, isPlugin := g.rbac.(router.PluginRouteDecider); isPlugin && route.PluginPattern != "" {
			ok, err = decider.DecidePluginRoute(r, userID, env, string(perm), route.PluginPattern)
		} else if route.StackParam != "" {
			ok, err = g.rbac.StackRouteDecision(r, userID, env, params[route.StackParam], perm)
		} else {
			ok, err = g.rbac.RouteDecision(r, userID, env, perm)
		}
		if err != nil || ok {
			return ok, err
		}
	}
	return false, nil
}

// asMatchedRoute returns r as the guarded host route will see it once chi has matched it: the
// gate runs ahead of that match, so without the pattern and parameters a deny or policy bound
// to one resource (a stack, a container by id) would be missed here and only refuse at replay.
// Only the decision reads the copy; the request routed onwards keeps its own routing state.
func asMatchedRoute(r *http.Request, route *guardedRoute, params map[string]string) *http.Request {
	rctx := chi.NewRouteContext()
	rctx.RoutePatterns = []string{"/api" + route.Pattern}
	for k, v := range params {
		rctx.URLParams.Add(k, v)
	}
	return r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, rctx))
}

func (g *Gate) hold(w http.ResponseWriter, r *http.Request, user *auth.User, env string, rule *Rule, route *guardedRoute, params map[string]string, body []byte) {
	resource := params[route.ResourceParam]
	if resource == "" {
		resource = bodyField(body, route.ResourceBodyField)
	}
	path := r.URL.Path
	if r.URL.RawQuery != "" {
		path += "?" + r.URL.RawQuery
	}
	keyID := ""
	if key := rbac.APIKeyFromContext(r.Context()); key != nil {
		keyID = key.KeyID
	}
	req, created, err := g.svc.Hold(r.Context(), HoldInput{
		Rule: rule, Category: route.Category, RequesterID: user.ID, RequesterName: user.Username,
		EnvironmentID: env, Method: r.Method, Path: path, RoutePattern: "/api" + route.Pattern,
		ResourceName: resource, Body: body, APIKeyID: keyID,
	})
	if err != nil {
		g.logger.Error("approvals: holding request", "error", err, "category", route.Category)
		response.InternalErrorCause(w, r, i18n.ErrInternalServer, err)
		return
	}
	if created {
		if g.audit != nil {
			g.audit.Log(r, audit.Entry{
				Action:        "approval.request",
				Severity:      "warning",
				EntityType:    "approval",
				EntityID:      req.ID,
				EntityName:    route.Category,
				Details:       fmt.Sprintf("held %s %s resource=%s required=%d", r.Method, "/api"+route.Pattern, resource, req.RequiredApprovers),
				EnvironmentID: env,
			})
		}
		if g.notify != nil {
			g.notify(req)
		}
	}
	response.ErrCodeWithData(w, r, http.StatusAccepted, i18n.ErrForbidden, HeldResponse{
		Reason:            ReasonApprovalRequired,
		ApprovalID:        req.ID,
		Category:          req.Category,
		RequiredApprovers: req.RequiredApprovers,
		ExpiresAt:         req.ExpiresAt,
	})
}
