// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/therealmcsparrow/mcharbor-addons/plugins/addon-ingress/backend/internal/i18n"
	"github.com/therealmcsparrow/mcharbor-addons/plugins/addon-ingress/backend/internal/response"
)

// Upgrade sentinels the handler maps onto i18n codes.
var (
	// ErrUpgradeFailed means the upgraded controller did not come up or rejected the configuration and the previous one was restored.
	ErrUpgradeFailed = errors.New("ingress: the upgraded controller did not come up, the previous one was restored")
	// ErrAlreadyCurrent means the controller already runs the pinned image.
	ErrAlreadyCurrent = errors.New("ingress: the controller already runs the current image")
	// ErrUpgradeUnconfirmed means the request did not carry the confirmation.
	ErrUpgradeUnconfirmed = errors.New("ingress: the upgrade was not confirmed")
)

// upgradeSettle is how long a freshly started controller is given before it is judged: a Caddy that
// rejects its configuration exits a moment after it starts, and a container that is merely started
// would pass an immediate check. A variable so a test need not wait.
var upgradeSettle = 3 * time.Second

// UpgradeRequest carries the operator's confirmation: an upgrade recreates the proxy container, which
// drops connections for a moment.
type UpgradeRequest struct {
	Confirm bool `json:"confirm"`
}

// UpgradeResult names the image the controller ran and the one it runs now.
type UpgradeResult struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// UpgradeController recreates the controller on the image it should run (the stock pin, or the WAF pin
// once the environment has switched). Routes and certificates live in the stored routes and the volumes,
// which are kept; the configuration is rendered again for the new image (so it gains per-host metrics)
// and applied through the same validate-and-reload as any change. If the new container does not stay
// up, or its configuration is refused, the previous image and its last good configuration are put back
// and the call fails with ErrUpgradeFailed.
func (s *Service) UpgradeController(ctx context.Context, envID string) (UpgradeResult, error) {
	c, err := s.st.controller(ctx, envID)
	if err != nil {
		return UpgradeResult{}, err
	}
	if c == nil {
		return UpgradeResult{}, ErrNotInstalled
	}
	target, err := s.desiredImage(ctx, *c)
	if err != nil {
		return UpgradeResult{}, err
	}
	if c.Image == target {
		return UpgradeResult{From: c.Image, To: target}, ErrAlreadyCurrent
	}
	return s.switchImage(ctx, envID, *c, target)
}

// switchImage recreates the controller on target with rollback; UpgradeController and the first enable
// of the firewall both go through it.
func (s *Service) switchImage(ctx context.Context, envID string, c Controller, target string) (UpgradeResult, error) {
	res := UpgradeResult{From: c.Image, To: target}
	routes, err := s.st.routes(ctx, envID)
	if err != nil {
		return res, err
	}
	next, err := s.render(ctx, envID, target, c.AcmeEmail, routes)
	if err != nil {
		return res, err
	}
	previous := c
	if previous.LastGood == "" {
		if previous.LastGood, err = s.render(ctx, envID, previous.Image, previous.AcmeEmail, routes); err != nil {
			return res, err
		}
	}
	// Remove keeps the config, data and autosave volumes: certificates are not re-issued.
	if err := s.eng.Remove(ctx, envID, false); err != nil {
		return res, err
	}
	cause := s.startUpgraded(ctx, envID, previous, target, next)
	if cause == nil {
		return res, nil
	}
	rbErr := s.rollbackController(ctx, envID, previous, routes)
	return res, errors.Join(ErrUpgradeFailed, cause, rbErr)
}

// startUpgraded creates the controller on image, waits for it to stay up, stores the new image and
// applies the stored routes to it.
func (s *Service) startUpgraded(ctx context.Context, envID string, previous Controller, image, cfg string) error {
	if err := s.eng.Install(ctx, envID, image, cfg); err != nil {
		return fmt.Errorf("creating the upgraded controller: %w", err)
	}
	if upgradeSettle > 0 {
		select {
		case <-time.After(upgradeSettle):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	live, err := s.eng.Inspect(ctx, envID)
	if err != nil {
		return err
	}
	if live == nil || !live.Running {
		return errors.New("the upgraded controller is not running")
	}
	next := previous
	next.Image, next.LastGood, next.LastError = image, cfg, ""
	if err := s.st.saveController(ctx, next); err != nil {
		return err
	}
	if err := s.reapply(ctx, envID); err != nil {
		return fmt.Errorf("applying the routes to the upgraded controller: %w", err)
	}
	return nil
}

// rollbackController puts the previous image, its last good configuration and its stored row back, then
// re-joins the route targets to the network. Errors are returned for the caller to report beside the cause.
func (s *Service) rollbackController(ctx context.Context, envID string, previous Controller, routes []Route) error {
	var errs []error
	if err := s.eng.Remove(ctx, envID, false); err != nil {
		errs = append(errs, fmt.Errorf("removing the failed controller: %w", err))
	}
	if err := s.eng.Install(ctx, envID, previous.Image, previous.LastGood); err != nil {
		errs = append(errs, fmt.Errorf("restoring the previous controller: %w", err))
	}
	if err := s.st.saveController(ctx, previous); err != nil {
		errs = append(errs, err)
	}
	s.connect(ctx, envID, routes)
	return errors.Join(errs...)
}

// HandleUpgrade recreates the controller on the pinned image. POST /api/ingress/controller/upgrade?env=
// with {"confirm": true}.
func (h *Handler) HandleUpgrade(w http.ResponseWriter, r *http.Request) {
	envID, ok := h.guard(w, r)
	if !ok {
		return
	}
	var in UpgradeRequest
	if err := response.Decode(r, &in); err != nil {
		response.ErrCause(w, r, http.StatusBadRequest, i18n.ErrInvalidBody, err)
		return
	}
	if !in.Confirm {
		response.Err(w, r, http.StatusBadRequest, i18n.ErrUpgradeUnconfirmed)
		return
	}
	res, err := h.svc.UpgradeController(r.Context(), envID)
	switch {
	case errors.Is(err, ErrAlreadyCurrent):
		response.Err(w, r, http.StatusConflict, i18n.ErrAlreadyCurrent)
		return
	case errors.Is(err, ErrUpgradeFailed):
		h.log("ingress controller upgrade failed", "env", envID, "error", err)
		response.ErrCause(w, r, http.StatusBadGateway, i18n.ErrUpgradeFailed, err)
		return
	case err != nil:
		h.fail(w, r, err, i18n.ErrInstallFailed, "ingress controller upgrade failed", "env", envID)
		return
	}
	h.audit(r, "controller", "upgraded", envID, res.To, envID, "warning")
	response.OK(w, res)
}
