// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
)

// decodeLocationsMove reads and validates the locations a move would store.
func decodeLocationsMove(w http.ResponseWriter, r *http.Request) (string, Locations, bool) {
	envID := chi.URLParam(r, "envId")
	if envID == "" {
		fail(w, r, http.StatusBadRequest, codeBadRequest)
		return "", Locations{}, false
	}
	var req Locations
	if err := decode(r, &req); err != nil {
		failErr(w, r, http.StatusBadRequest, codeBadRequest, err)
		return "", Locations{}, false
	}
	if _, err := normalizeLocations(req); err != nil {
		failErr(w, r, http.StatusBadRequest, codeInvalidPath, err)
		return "", Locations{}, false
	}
	return envID, req, true
}

// HandlePlanLocationsMove serves POST /api/compute/locations/{envId}/move/plan.
//
// Read-only: it reports which roots would move, how much data and which guests
// would be shut down, so the operator confirms a real number.
func (h *Handler) HandlePlanLocationsMove(w http.ResponseWriter, r *http.Request) {
	if _, authed := requireUser(r); !authed {
		fail(w, r, http.StatusUnauthorized, codeUnauthorized)
		return
	}
	envID, req, valid := decodeLocationsMove(w, r)
	if !valid {
		return
	}
	plan, err := h.svc.PlanLocationsMove(r.Context(), envID, req)
	if err != nil {
		if errors.Is(err, ErrInvalidLocation) {
			failErr(w, r, http.StatusBadRequest, codeInvalidPath, err)
			return
		}
		status, code, detail := h.classify("locations.move.plan", err)
		failWithData(w, r, status, code, detail, err, plan)
		return
	}
	ok(w, plan)
}

// HandleStartLocationsMove serves POST /api/compute/locations/{envId}/move.
//
// Destructive and long: it shuts every running guest on the host down, moves
// the data and stores the new locations once the host reports it is done.
func (h *Handler) HandleStartLocationsMove(w http.ResponseWriter, r *http.Request) {
	userID, authed := requireUser(r)
	if !authed {
		fail(w, r, http.StatusUnauthorized, codeUnauthorized)
		return
	}
	envID, req, valid := decodeLocationsMove(w, r)
	if !valid {
		return
	}
	status, err := h.svc.StartLocationsMove(r.Context(), envID, req)
	if err != nil {
		if errors.Is(err, ErrInvalidLocation) {
			failErr(w, r, http.StatusBadRequest, codeInvalidPath, err)
			return
		}
		httpStatus, code, detail := h.classify("locations.move.start", err)
		failWithData(w, r, httpStatus, code, detail, err, status)
		return
	}
	h.emit(userID, "plugin.compute.locations.moving", map[string]any{
		"environmentId": envID,
		"vmPath":        req.VMPath, "diskPath": req.DiskPath, "imagePath": req.ImagePath,
	})
	ok(w, status)
}

// HandleLocationsMoveStatus serves GET /api/compute/locations/{envId}/move.
//
// Polled while a move runs: the request that started it returned at once and
// the move takes as long as the disk does.
func (h *Handler) HandleLocationsMoveStatus(w http.ResponseWriter, r *http.Request) {
	if _, authed := requireUser(r); !authed {
		fail(w, r, http.StatusUnauthorized, codeUnauthorized)
		return
	}
	envID := chi.URLParam(r, "envId")
	if envID == "" {
		fail(w, r, http.StatusBadRequest, codeBadRequest)
		return
	}
	ok(w, h.svc.LocationsMoveStatus(envID))
}
