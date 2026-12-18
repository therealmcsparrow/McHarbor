// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"strings"
	"time"
)

const (
	maxWAFEventsListed = 500
	wafEventRetention  = 30 * 24 * time.Hour
	wafEventTimeLayout = "2006-01-02T15:04:05.000000000Z"
)

// WAFRouteState is one route as the firewall tab shows it.
type WAFRouteState struct {
	RouteID    string         `json:"routeId"`
	Host       string         `json:"host"`
	PathPrefix string         `json:"pathPrefix"`
	Mode       WAFMode        `json:"mode"`
	Exclusions []WAFExclusion `json:"exclusions"`
	// PrefixConflict marks a route saved before duplicates were refused whose prefix Caddy reads as another
	// route's on the same host; the firewall gives both the strictest of their modes until one is changed.
	PrefixConflict bool `json:"prefixConflict"`
}

// WAFOverview is the firewall tab's read: settings, per-route modes and whether the controller can
// enforce them yet.
type WAFOverview struct {
	Settings WAFSettings     `json:"settings"`
	Routes   []WAFRouteState `json:"routes"`
	// Installed is whether the environment has a controller; Active whether it runs the WAF image.
	Installed bool `json:"installed"`
	Active    bool `json:"active"`
	// ImageAvailable is false while this release carries no pinned WAF image digest.
	ImageAvailable bool   `json:"imageAvailable"`
	Image          string `json:"image"`
}

// WAFModeResult reports a mode change and whether it moved the controller onto the WAF image.
type WAFModeResult struct {
	Route    WAFRouteState  `json:"route"`
	Previous WAFMode        `json:"previous"`
	Switched bool           `json:"switched"`
	Upgrade  *UpgradeResult `json:"upgrade,omitempty"`
}

// WAF reads the firewall overview of an environment.
func (s *Service) WAF(ctx context.Context, envID string) (WAFOverview, error) {
	out := WAFOverview{ImageAvailable: pinnedCaddyWAFImage != "", Routes: []WAFRouteState{}}
	settings, err := s.st.wafSettings(ctx, envID)
	if err != nil {
		return out, err
	}
	out.Settings = settings
	if c, err := s.st.controller(ctx, envID); err != nil {
		return out, err
	} else if c != nil {
		out.Installed, out.Image, out.Active = true, c.Image, ImageIsWAF(c.Image)
	}
	routes, err := s.st.routes(ctx, envID)
	if err != nil {
		return out, err
	}
	excl, err := s.st.exclusions(ctx, envID)
	if err != nil {
		return out, err
	}
	for _, r := range routes {
		st := wafRouteState(r, excl[r.ID])
		_, st.PrefixConflict = tiedRoute(r, routes)
		out.Routes = append(out.Routes, st)
	}
	return out, nil
}

// PrefixConflicts lists, per environment with a controller, the routes whose prefix ties another route's
// on the same host. Validation refuses new ones; these are rows saved before it did.
func (s *Service) PrefixConflicts(ctx context.Context) (map[string][]string, error) {
	envs, err := s.st.controllerEnvs(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string][]string{}
	for _, envID := range envs {
		routes, err := s.st.routes(ctx, envID)
		if err != nil {
			return nil, err
		}
		for _, r := range routes {
			if _, tied := tiedRoute(r, routes); tied {
				out[envID] = append(out[envID], r.Host+r.PathPrefix)
			}
		}
	}
	return out, nil
}

func wafRouteState(r Route, excl []WAFExclusion) WAFRouteState {
	if excl == nil {
		excl = []WAFExclusion{}
	}
	return WAFRouteState{RouteID: r.ID, Host: r.Host, PathPrefix: r.PathPrefix, Mode: r.WAFMode, Exclusions: excl}
}

// SetWAFSettings stores the paranoia level, threshold and request body limit and re-applies; a refused
// config puts the previous settings back. It returns the previous and the stored settings.
func (s *Service) SetWAFSettings(ctx context.Context, envID string, in WAFSettings, user string) (WAFSettings, WAFSettings, error) {
	prev, err := s.st.wafSettings(ctx, envID)
	if err != nil {
		return prev, prev, err
	}
	next := prev
	next.ParanoiaLevel, next.InboundThreshold, next.RequestBodyLimitMiB, next.UpdatedBy =
		in.ParanoiaLevel, in.InboundThreshold, in.RequestBodyLimitMiB, user
	if err := ValidWAFSettings(next); err != nil {
		return prev, prev, err
	}
	if err := s.st.saveWAFSettings(ctx, next); err != nil {
		return prev, prev, err
	}
	if err := s.reapply(ctx, envID); err != nil {
		if errors.Is(err, ErrConfigRejected) || errors.Is(err, ErrReloadFailed) {
			if rErr := s.st.saveWAFSettings(ctx, prev); rErr != nil {
				return prev, prev, errors.Join(err, rErr)
			}
		}
		return prev, prev, err
	}
	stored, err := s.st.wafSettings(ctx, envID)
	return prev, stored, err
}

// SwitchRequired reports whether setting mode on a route of the environment would recreate the
// controller on the firewall image, which also takes ingress.manage.
func (s *Service) SwitchRequired(ctx context.Context, envID string, mode WAFMode) (bool, error) {
	if mode == WAFOff {
		return false, nil
	}
	ctrl, err := s.st.controller(ctx, envID)
	if err != nil || ctrl == nil {
		return false, err
	}
	return !ImageIsWAF(ctrl.Image), nil
}

// SetRouteWAFMode changes one route's mode. The first non-off mode on an environment whose controller
// still runs the stock image moves it to the WAF image through the upgrade path, which needs confirm
// because the proxy is recreated; a failed switch or a refused config restores the previous mode.
func (s *Service) SetRouteWAFMode(ctx context.Context, envID, routeID string, mode WAFMode, confirm bool, user string) (WAFModeResult, error) {
	route, err := s.st.route(ctx, envID, routeID)
	if err != nil {
		return WAFModeResult{}, err
	}
	res := WAFModeResult{Previous: route.WAFMode}
	if _, err := ParseWAFMode(string(mode)); err != nil {
		return res, err
	}
	if mode == route.WAFMode {
		res.Route = wafRouteState(route, nil)
		return res, nil
	}
	if mode != WAFOff && pinnedCaddyWAFImage == "" {
		return res, ErrWAFImageUnpinned
	}
	ctrl, err := s.st.controller(ctx, envID)
	if err != nil {
		return res, err
	}
	switching := mode != WAFOff && ctrl != nil && !ImageIsWAF(ctrl.Image)
	if switching && !confirm {
		return res, ErrWAFSwitchUnconfirmed
	}
	if err := s.st.setRouteWAFMode(ctx, envID, routeID, mode); err != nil {
		return res, err
	}
	restore := func(cause error) error {
		if rErr := s.st.setRouteWAFMode(ctx, envID, routeID, route.WAFMode); rErr != nil {
			return errors.Join(cause, rErr)
		}
		return cause
	}
	if switching {
		up, err := s.switchImage(ctx, envID, *ctrl, pinnedCaddyWAFImage)
		if err != nil {
			return res, restore(err)
		}
		res.Switched, res.Upgrade = true, &up
		settings, err := s.st.wafSettings(ctx, envID)
		if err != nil {
			return res, err
		}
		settings.ImageSwitchedAt, settings.UpdatedBy = now(), user
		if err := s.st.saveWAFSettings(ctx, settings); err != nil {
			return res, err
		}
	} else if err := s.reapply(ctx, envID); err != nil {
		if errors.Is(err, ErrConfigRejected) || errors.Is(err, ErrReloadFailed) {
			return res, restore(err)
		}
		return res, err
	}
	updated, err := s.st.route(ctx, envID, routeID)
	if err != nil {
		return res, err
	}
	res.Route = wafRouteState(updated, nil)
	return res, nil
}

// AddExclusion stores a structured exclusion on a route and re-applies; a refused config removes it.
func (s *Service) AddExclusion(ctx context.Context, envID, routeID string, in WAFExclusion, user string) (WAFExclusion, error) {
	if _, err := s.st.route(ctx, envID, routeID); err != nil {
		return in, err
	}
	e := WAFExclusion{
		ID: newID(), RouteID: routeID, Kind: strings.TrimSpace(in.Kind), RuleID: in.RuleID,
		TargetKind: strings.TrimSpace(in.TargetKind), TargetName: strings.TrimSpace(in.TargetName),
		Note: strings.TrimSpace(in.Note), CreatedBy: user, CreatedAt: now(),
	}
	if err := ValidExclusion(e); err != nil {
		return e, err
	}
	all, err := s.st.exclusions(ctx, envID)
	if err != nil {
		return e, err
	}
	if len(all[routeID]) >= maxExclusionsPerRoute {
		return e, ErrTooManyExclusions
	}
	if err := s.st.insertExclusion(ctx, e); err != nil {
		return e, err
	}
	if err := s.reapply(ctx, envID); err != nil {
		if errors.Is(err, ErrConfigRejected) || errors.Is(err, ErrReloadFailed) {
			if dErr := s.st.deleteExclusion(ctx, routeID, e.ID); dErr != nil {
				return e, errors.Join(err, dErr)
			}
		}
		return e, err
	}
	return e, nil
}

// RemoveExclusion deletes an exclusion from a route of the environment and re-applies.
func (s *Service) RemoveExclusion(ctx context.Context, envID, routeID, id string) (WAFExclusion, error) {
	if _, err := s.st.route(ctx, envID, routeID); err != nil {
		return WAFExclusion{}, err
	}
	all, err := s.st.exclusions(ctx, envID)
	if err != nil {
		return WAFExclusion{}, err
	}
	var found *WAFExclusion
	for i := range all[routeID] {
		if all[routeID][i].ID == id {
			found = &all[routeID][i]
		}
	}
	if found == nil {
		return WAFExclusion{}, ErrExclusionNotFound
	}
	if err := s.st.deleteExclusion(ctx, routeID, id); err != nil {
		return *found, err
	}
	return *found, s.reapply(ctx, envID)
}

// WAFEvents lists an environment's newest events, optionally for one route and since a time.
func (s *Service) WAFEvents(ctx context.Context, envID, routeID string, since time.Time) ([]WAFEvent, error) {
	from := ""
	if !since.IsZero() {
		from = since.UTC().Format(wafEventTimeLayout)
	}
	return s.st.wafEvents(ctx, envID, routeID, from, maxWAFEventsListed)
}
