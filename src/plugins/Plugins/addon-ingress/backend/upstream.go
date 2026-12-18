// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"

	"github.com/therealmcsparrow/mcharbor-addons/plugins/addon-ingress/backend/internal/i18n"
	"github.com/therealmcsparrow/mcharbor-addons/plugins/addon-ingress/backend/internal/response"
)

// serviceAliasSuffix marks a route target that is a compose-service alias on the ingress network
// rather than a container name. No container name carries it, so it cannot be mistaken for one.
const serviceAliasSuffix = ".svc"

// ErrUpstreamUnsupported is returned when the engine cannot attach replicas to the ingress network.
var ErrUpstreamUnsupported = errors.New("ingress: this engine cannot pin a service upstream")

// ErrInvalidAlias is the reason shown on a route whose target ends in the service-alias suffix but is
// not of the form <service>.<project>.svc.
var ErrInvalidAlias = errors.New("ingress: the target looks like a service alias but names no service and project")

// ErrInvalidService is returned for a compose project or service name that is not a plain token.
var ErrInvalidService = errors.New("ingress: invalid compose project or service name")

var composeNameRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,62}$`)

// upstreamEngine is the optional engine surface that puts every running replica of one compose
// service on the ingress network under a shared alias, and returns the names of those replicas.
type upstreamEngine interface {
	SyncReplicas(ctx context.Context, envID, project, service, alias string) ([]string, error)
	// Replicas lists the running replicas' names without attaching them to anything.
	Replicas(ctx context.Context, envID, project, service string) ([]string, error)
}

// ServiceAlias is the name the ingress network resolves to every replica of project's service.
// It is qualified with the project, because two stacks may both define a service called web and
// the ingress network is shared between them.
func ServiceAlias(project, service string) string {
	return service + "." + project + serviceAliasSuffix
}

// isServiceAlias reports whether a route target names a compose service alias.
func isServiceAlias(target string) bool { return strings.HasSuffix(target, serviceAliasSuffix) }

// UpstreamRequest names the compose service whose replicas the proxy should balance over. Release
// undoes it: routes that name the service alias go back to one running replica, which keeps working
// after autoscaling is turned off because nothing then keeps the alias members attached.
type UpstreamRequest struct {
	Project string `json:"project"`
	Service string `json:"service"`
	Release bool   `json:"release"`
}

// splitAlias returns the compose project and service an alias names; service names may contain dots
// but a project name never does, so the project is what follows the last dot.
func splitAlias(alias string) (project, service string, ok bool) {
	base := strings.TrimSuffix(alias, serviceAliasSuffix)
	i := strings.LastIndexByte(base, '.')
	if base == alias || i <= 0 || i == len(base)-1 {
		return "", "", false
	}
	return base[i+1:], base[:i], true
}

// attachAliases removes every service alias from targets and re-joins the running replicas of each
// to the ingress network under it, which a recreated replica has lost. A failure is returned keyed by
// the alias so the route that uses it shows the reason.
func (s *Service) attachAliases(ctx context.Context, envID string, targets *[]string) map[string]string {
	failed := map[string]string{}
	var plain []string
	for _, t := range *targets {
		if !isServiceAlias(t) {
			plain = append(plain, t)
			continue
		}
		project, service, parsed := splitAlias(t)
		if !parsed {
			// A target that ends in the alias suffix but names no service and project would otherwise
			// be dropped and the route left pointing at a name nothing resolves.
			failed[t] = ErrInvalidAlias.Error()
			continue
		}
		eng, ok := s.eng.(upstreamEngine)
		if !ok {
			failed[t] = ErrUpstreamUnsupported.Error()
			continue
		}
		if _, err := eng.SyncReplicas(ctx, envID, project, service, t); err != nil {
			failed[t] = err.Error()
		}
	}
	*targets = plain
	return failed
}

// UpstreamResult says what a sync did: the alias, how many replicas now answer it and how many
// routes were pointed at it.
type UpstreamResult struct {
	Alias    string `json:"alias"`
	Replicas int    `json:"replicas"`
	Routes   int    `json:"routes"`
}

// SyncUpstream attaches every running replica of the service to the ingress network under its
// alias and points the routes that target one of those replicas at the alias, so the proxy
// load-balances over all of them. It is idempotent: the host calls it after each scale, because a
// replica compose starts later is on the project network only. A rejected config restores the
// routes it changed.
func (s *Service) SyncUpstream(ctx context.Context, envID string, in UpstreamRequest) (UpstreamResult, error) {
	if !composeNameRe.MatchString(in.Project) || !composeNameRe.MatchString(in.Service) {
		return UpstreamResult{}, ErrInvalidService
	}
	eng, ok := s.eng.(upstreamEngine)
	if !ok {
		return UpstreamResult{}, ErrUpstreamUnsupported
	}
	c, err := s.st.controller(ctx, envID)
	if err != nil {
		return UpstreamResult{}, err
	}
	if c == nil {
		return UpstreamResult{}, ErrNotInstalled
	}
	alias := ServiceAlias(in.Project, in.Service)
	if in.Release {
		return s.releaseUpstream(ctx, envID, eng, in, alias)
	}
	names, err := eng.SyncReplicas(ctx, envID, in.Project, in.Service, alias)
	if err != nil {
		return UpstreamResult{}, err
	}
	res := UpstreamResult{Alias: alias, Replicas: len(names)}
	routes, err := s.st.routes(ctx, envID)
	if err != nil {
		return res, err
	}
	var changed []Route
	for _, r := range routes {
		if r.Target == alias || !containsString(names, r.Target) {
			continue
		}
		prev := r
		r.Target, r.UpdatedAt = alias, now()
		if err := s.st.updateRoute(ctx, r); err != nil {
			return res, errors.Join(err, s.restoreRoutes(ctx, changed))
		}
		changed = append(changed, prev)
	}
	res.Routes = len(changed)
	if len(changed) == 0 {
		return res, nil
	}
	if err := s.reapply(ctx, envID); err != nil {
		return res, errors.Join(err, s.restoreRoutes(ctx, changed))
	}
	return res, nil
}

// releaseUpstream points the routes that name the alias back at the first running replica, joins
// that replica to the network as any single-container route is, and reloads. With no replica
// running there is nothing to point at, so the routes stay on the alias and the call changes nothing.
func (s *Service) releaseUpstream(ctx context.Context, envID string, eng upstreamEngine, in UpstreamRequest, alias string) (UpstreamResult, error) {
	res := UpstreamResult{Alias: alias}
	names, err := eng.Replicas(ctx, envID, in.Project, in.Service)
	if err != nil {
		return res, err
	}
	res.Replicas = len(names)
	if len(names) == 0 {
		return res, nil
	}
	routes, err := s.st.routes(ctx, envID)
	if err != nil {
		return res, err
	}
	var changed []Route
	for _, r := range routes {
		if r.Target != alias {
			continue
		}
		prev := r
		r.Target, r.UpdatedAt = names[0], now()
		if err := s.st.updateRoute(ctx, r); err != nil {
			return res, errors.Join(err, s.restoreRoutes(ctx, changed))
		}
		changed = append(changed, prev)
	}
	res.Routes = len(changed)
	if len(changed) == 0 {
		return res, nil
	}
	if err := s.reapply(ctx, envID); err != nil {
		return res, errors.Join(err, s.restoreRoutes(ctx, changed))
	}
	return res, nil
}

// restoreRoutes writes the previous rows back after a failed sync.
func (s *Service) restoreRoutes(ctx context.Context, prev []Route) error {
	var errs []error
	for _, r := range prev {
		if err := s.st.updateRoute(ctx, r); err != nil {
			errs = append(errs, fmt.Errorf("restoring route %s: %w", r.ID, err))
		}
	}
	return errors.Join(errs...)
}

// HandleUpstream answers the ingress-metrics upstream route. POST /api/ingress/upstreams?env=
func (h *Handler) HandleUpstream(w http.ResponseWriter, r *http.Request) {
	envID, ok := h.guard(w, r)
	if !ok {
		return
	}
	var in UpstreamRequest
	if err := response.Decode(r, &in); err != nil {
		response.ErrCause(w, r, http.StatusBadRequest, i18n.ErrInvalidBody, err)
		return
	}
	res, err := h.svc.SyncUpstream(r.Context(), envID, in)
	if errors.Is(err, ErrInvalidService) {
		response.Err(w, r, http.StatusBadRequest, i18n.ErrInvalidTarget)
		return
	}
	if err != nil {
		h.fail(w, r, err, i18n.ErrSaveFailed, "ingress upstream sync failed", "env", envID, "project", in.Project, "service", in.Service)
		return
	}
	h.audit(r, "upstream", "synced", res.Alias, res.Alias, envID, "info")
	response.OK(w, res)
}
