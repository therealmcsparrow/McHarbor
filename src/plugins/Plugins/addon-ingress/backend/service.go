// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"golang.org/x/crypto/bcrypt"
)

// Service sentinels the handler maps onto i18n codes.
var (
	ErrAlreadyInstalled = errors.New("ingress: controller already installed")
	ErrNotInstalled     = errors.New("ingress: controller not installed")
)

const minPasswordLen = 8

// PortConflictError names the containers holding 80 or 443.
type PortConflictError struct{ Holders []PortHolder }

// Error lists each holder so the operator sees which container to move.
func (e *PortConflictError) Error() string {
	parts := make([]string, 0, len(e.Holders))
	for _, h := range e.Holders {
		parts = append(parts, fmt.Sprintf("%s (port %d)", h.Container, h.Port))
	}
	return "ports 80/443 are already published by: " + strings.Join(parts, ", ")
}

// Service holds the ingress business logic: persistence plus the container engine.
type Service struct {
	st  *store
	eng engineAPI

	routeMu sync.Mutex
}

// Status reports the persisted settings and the live container together.
func (s *Service) Status(ctx context.Context, envID string) (ControllerStatus, error) {
	st := ControllerStatus{Container: controllerContainer, Network: ingressNetwork, Image: controllerImage}
	ctrl, err := s.st.controller(ctx, envID)
	if err != nil {
		return st, err
	}
	if ctrl == nil {
		return st, nil
	}
	st.Installed, st.AcmeEmail, st.LastError, st.Image = true, ctrl.AcmeEmail, ctrl.LastError, ctrl.Image
	want, err := s.desiredImage(ctx, *ctrl)
	if err != nil {
		return st, err
	}
	st.UpgradeAvailable = ctrl.Image != want
	routes, err := s.st.routes(ctx, envID)
	if err != nil {
		return st, err
	}
	st.RouteCount = len(routes)
	live, err := s.eng.Inspect(ctx, envID)
	if err != nil {
		return st, err
	}
	if live == nil {
		st.State = "missing"
		return st, nil
	}
	st.Running, st.State, st.StartedAt = live.Running, live.State, live.StartedAt
	return st, nil
}

// Install refuses when 80/443 are taken, then creates the controller and
// applies every stored route.
func (s *Service) Install(ctx context.Context, envID, email string) error {
	if err := ValidEmail(email); err != nil {
		return err
	}
	if c, err := s.st.controller(ctx, envID); err != nil {
		return err
	} else if c != nil {
		return ErrAlreadyInstalled
	}
	ports, err := s.eng.PublishedPorts(ctx, envID)
	if err != nil {
		return err
	}
	if holders := FindPortConflicts(ports); len(holders) > 0 {
		return &PortConflictError{Holders: holders}
	}
	routes, err := s.st.routes(ctx, envID)
	if err != nil {
		return err
	}
	image := controllerImage
	waf, err := s.st.wafSettings(ctx, envID)
	if err != nil {
		return err
	}
	if anyWAFRoute(routes) || waf.ImageSwitchedAt != "" {
		// Routes stored with a firewall mode before the controller existed install straight onto the WAF image.
		if pinnedCaddyWAFImage == "" {
			return ErrWAFImageUnpinned
		}
		image = pinnedCaddyWAFImage
	}
	cfg, err := s.render(ctx, envID, image, email, routes)
	if err != nil {
		return err
	}
	if err := s.eng.Install(ctx, envID, image, cfg); err != nil {
		return err
	}
	if err := s.syncWakeFiles(ctx, envID, routes); err != nil {
		return err
	}
	if err := s.st.saveController(ctx, Controller{EnvironmentID: envID, AcmeEmail: email, Image: image, LastGood: cfg}); err != nil {
		return err
	}
	if image != controllerImage && waf.ImageSwitchedAt == "" {
		waf.ImageSwitchedAt = now()
		if err := s.st.saveWAFSettings(ctx, waf); err != nil {
			return err
		}
	}
	s.connect(ctx, envID, routes)
	return nil
}

// anyWAFRoute reports whether any route runs the rule set.
func anyWAFRoute(routes []Route) bool {
	for _, r := range routes {
		if r.WAFMode != WAFOff && r.WAFMode != "" {
			return true
		}
	}
	return false
}

// desiredImage is the image the controller should run: the WAF pin once the environment has switched
// (turning the firewall off later keeps it, so there is no flip-flop), the stock pin otherwise. An
// unpinned WAF build leaves a switched controller where it is.
func (s *Service) desiredImage(ctx context.Context, c Controller) (string, error) {
	waf, err := s.st.wafSettings(ctx, c.EnvironmentID)
	if err != nil {
		return "", err
	}
	if ImageIsWAF(c.Image) || waf.ImageSwitchedAt != "" {
		if pinnedCaddyWAFImage == "" {
			return c.Image, nil
		}
		return pinnedCaddyWAFImage, nil
	}
	return controllerImage, nil
}

// render is RenderCaddyfileWAF with the environment's firewall settings and exclusions loaded.
func (s *Service) render(ctx context.Context, envID, image, email string, routes []Route) (string, error) {
	if !ImageIsWAF(image) {
		return RenderCaddyfileFor(image, email, routes)
	}
	settings, err := s.st.wafSettings(ctx, envID)
	if err != nil {
		return "", err
	}
	excl, err := s.st.exclusions(ctx, envID)
	if err != nil {
		return "", err
	}
	return RenderCaddyfileWAF(image, email, routes, &wafRender{Settings: settings, Exclusions: excl})
}

// Uninstall removes the controller and, unless purge is set, keeps the
// certificate volume so a reinstall does not re-issue every certificate.
func (s *Service) Uninstall(ctx context.Context, envID string, purge bool) error {
	c, err := s.st.controller(ctx, envID)
	if err != nil {
		return err
	}
	if c == nil {
		return ErrNotInstalled
	}
	if err := s.eng.Remove(ctx, envID, purge); err != nil {
		return err
	}
	return s.st.deleteController(ctx, envID)
}

// Routes lists routes with each hostname's certificate when the controller is up.
func (s *Service) Routes(ctx context.Context, envID string) ([]Route, error) {
	routes, err := s.st.routes(ctx, envID)
	if err != nil {
		return nil, err
	}
	certs, _ := s.certsIfRunning(ctx, envID)
	for i := range routes {
		if c, ok := certs[routes[i].Host]; ok {
			c := c
			routes[i].Cert = &c
		}
	}
	return routes, nil
}

func (s *Service) certsIfRunning(ctx context.Context, envID string) (map[string]CertInfo, error) {
	c, err := s.st.controller(ctx, envID)
	if err != nil || c == nil {
		return nil, err
	}
	return s.eng.Certs(ctx, envID)
}

// Certs lists the stored certificates of the hostnames that have a route.
func (s *Service) Certs(ctx context.Context, envID string) ([]CertInfo, error) {
	routes, err := s.st.routes(ctx, envID)
	if err != nil {
		return nil, err
	}
	certs, err := s.certsIfRunning(ctx, envID)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	out := []CertInfo{}
	for _, r := range routes {
		if c, ok := certs[r.Host]; ok && !seen[r.Host] {
			seen[r.Host] = true
			out = append(out, c)
		}
	}
	return out, nil
}

func routeFromInput(envID string, in RouteInput, prev *Route) (Route, error) {
	r := Route{
		EnvironmentID: envID, Host: strings.ToLower(strings.TrimSpace(in.Host)), PathPrefix: strings.TrimSpace(in.PathPrefix),
		StripPrefix: in.StripPrefix, Target: strings.TrimSpace(in.Target), Port: in.Port, RedirectHTTPS: true,
	}
	if prev != nil {
		r.ID, r.CreatedAt, r.RedirectHTTPS = prev.ID, prev.CreatedAt, prev.RedirectHTTPS
		r.AuthUser, r.AuthHash, r.ManagedBy = prev.AuthUser, prev.AuthHash, prev.ManagedBy
		// An edit never wakes a sleeping stack: the route stays parked until the host gives it back.
		r.SleepProject, r.WakeURL, r.WakeToken = prev.SleepProject, prev.WakeURL, prev.WakeToken
	}
	if in.RedirectHTTPS != nil {
		r.RedirectHTTPS = *in.RedirectHTTPS
	}
	ips, err := NormalizeIPs(in.AllowIPs)
	if err != nil {
		return r, err
	}
	r.AllowIPs = ips
	switch {
	case in.ClearAuth || (in.AuthUser == "" && in.Password == ""):
		r.AuthUser, r.AuthHash = "", ""
	default:
		if err := ValidAuthUser(in.AuthUser); err != nil {
			return r, err
		}
		r.AuthUser = in.AuthUser
		if in.Password != "" {
			if len(in.Password) < minPasswordLen {
				return r, ErrWeakPassword
			}
			h, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
			if err != nil {
				return r, fmt.Errorf("hashing password: %w", err)
			}
			r.AuthHash = string(h)
		}
		if r.AuthHash == "" {
			return r, ErrWeakPassword
		}
	}
	return r, ValidateRoute(r)
}

// CreateRoute stores a route and reloads the proxy; a config the proxy rejects
// is rolled back so the stored routes always match what is running.
func (s *Service) CreateRoute(ctx context.Context, envID string, in RouteInput) (Route, error) {
	return s.createRoute(ctx, envID, in, "")
}

// createRoute is CreateRoute with an owner marker; the HTTP route API never sets one, so a
// marker can only come from this plugin's own hostname provider.
func (s *Service) createRoute(ctx context.Context, envID string, in RouteInput, managedBy string) (Route, error) {
	r, err := routeFromInput(envID, in, nil)
	if err != nil {
		return r, err
	}
	r.ManagedBy = managedBy
	r.ID, r.CreatedAt = newID(), now()
	r.UpdatedAt = r.CreatedAt
	if err := s.writeUnlessTied(ctx, envID, r, func() error { return s.st.insertRoute(ctx, r) }); err != nil {
		return r, err
	}
	if err := s.reapply(ctx, envID); err != nil {
		if errors.Is(err, ErrConfigRejected) || errors.Is(err, ErrReloadFailed) {
			if dErr := s.st.deleteRoute(ctx, envID, r.ID); dErr != nil {
				return r, errors.Join(err, dErr)
			}
		}
		return r, err
	}
	return s.st.route(ctx, envID, r.ID)
}

// writeUnlessTied refuses a tied prefix, then writes. The unique index on the stored prefix key is what
// stops two nodes of an active-active pair both passing the check; the lock only spares one node the
// failed insert. A unique violation is re-read so it maps to the same coded refusal as the check.
func (s *Service) writeUnlessTied(ctx context.Context, envID string, r Route, write func() error) error {
	s.routeMu.Lock()
	defer s.routeMu.Unlock()
	if err := s.refuseTiedPrefix(ctx, envID, r); err != nil {
		return err
	}
	err := write()
	if errors.Is(err, ErrRouteExists) {
		if tied := s.refuseTiedPrefix(ctx, envID, r); tied != nil {
			return tied
		}
	}
	return err
}

// refuseTiedPrefix refuses a route whose prefix Caddy would read as another route's on the same host:
// the exact same prefix stays ErrRouteExists, a case or trailing-slash variant is ErrRoutePrefixTaken.
func (s *Service) refuseTiedPrefix(ctx context.Context, envID string, r Route) error {
	routes, err := s.st.routes(ctx, envID)
	if err != nil {
		return err
	}
	other, tied := tiedRoute(r, routes)
	switch {
	case !tied:
		return nil
	case other.PathPrefix == r.PathPrefix:
		return ErrRouteExists
	default:
		return ErrRoutePrefixTaken
	}
}

// UpdateRoute replaces a route's settings, restoring the old row if the proxy rejects the new one.
func (s *Service) UpdateRoute(ctx context.Context, envID, id string, in RouteInput) (Route, error) {
	prev, err := s.st.route(ctx, envID, id)
	if err != nil {
		return prev, err
	}
	r, err := routeFromInput(envID, in, &prev)
	if err != nil {
		return r, err
	}
	r.UpdatedAt = now()
	r.PrefixConflict = false
	if err := s.writeUnlessTied(ctx, envID, r, func() error { return s.st.updateRoute(ctx, r) }); err != nil {
		return r, err
	}
	if err := s.reapply(ctx, envID); err != nil {
		if errors.Is(err, ErrConfigRejected) || errors.Is(err, ErrReloadFailed) {
			if uErr := s.st.updateRoute(ctx, prev); uErr != nil {
				return r, errors.Join(err, uErr)
			}
		}
		return r, err
	}
	return s.st.route(ctx, envID, id)
}

// DeleteRoute removes a route and reloads the proxy without it.
func (s *Service) DeleteRoute(ctx context.Context, envID, id string) (Route, error) {
	prev, err := s.st.route(ctx, envID, id)
	if err != nil {
		return prev, err
	}
	if err := s.st.deleteRoute(ctx, envID, id); err != nil {
		return prev, err
	}
	return prev, s.reapply(ctx, envID)
}

func (s *Service) connect(ctx context.Context, envID string, routes []Route) map[string]string {
	seen := map[string]bool{}
	var targets []string
	for _, r := range routes {
		if !seen[r.Target] {
			seen[r.Target] = true
			targets = append(targets, r.Target)
		}
	}
	failed := s.attachAliases(ctx, envID, &targets)
	for t, err := range s.eng.ConnectTargets(ctx, envID, targets) {
		failed[t] = err.Error()
	}
	_, wakeFailed := s.joinWake(ctx, envID, routes)
	for t, msg := range wakeFailed {
		if _, ok := failed[t]; !ok {
			failed[t] = msg
		}
	}
	return failed
}

// reapply renders every route, joins targets to the ingress network, and asks
// the controller to validate and reload. Without a controller the routes stay
// stored and are applied at install time.
func (s *Service) reapply(ctx context.Context, envID string) error {
	c, err := s.st.controller(ctx, envID)
	if err != nil {
		return err
	}
	if c == nil {
		return nil
	}
	routes, err := s.st.routes(ctx, envID)
	if err != nil {
		return err
	}
	cfg, err := s.render(ctx, envID, c.Image, c.AcmeEmail, routes)
	if err != nil {
		return err
	}
	routeErrs := s.connect(ctx, envID, routes)
	if err := s.syncWakeFiles(ctx, envID, routes); err != nil {
		return err
	}
	if err := s.eng.Apply(ctx, envID, cfg); err != nil {
		if rErr := s.st.recordApply(ctx, envID, "", err.Error()); rErr != nil {
			return errors.Join(err, rErr)
		}
		return err
	}
	if err := s.st.recordApply(ctx, envID, cfg, ""); err != nil {
		return err
	}
	return s.st.setRouteErrors(ctx, envID, routeErrs)
}

// Resync re-applies the stored routes, for the operator's "reload" action.
func (s *Service) Resync(ctx context.Context, envID string) error {
	c, err := s.st.controller(ctx, envID)
	if err != nil {
		return err
	}
	if c == nil {
		return ErrNotInstalled
	}
	return s.reapply(ctx, envID)
}
