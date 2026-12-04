// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package environments

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/response"
)

// maxLocationLabelLen caps the free-text place name so it stays a label, not a note.
const maxLocationLabelLen = 80

// Location is where an environment sits on the site map. It is not a
// connection detail, so anyone who can list environments may read it.
type Location struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	Label     string  `json:"label,omitempty"`
}

// LocationRequest sets or clears an environment location; both coordinates nil clears it.
type LocationRequest struct {
	Latitude  *float64 `json:"latitude"`
	Longitude *float64 `json:"longitude"`
	Label     string   `json:"label"`
}

// ErrInvalidLocation is returned when a coordinate is out of range, non-finite or given alone.
var ErrInvalidLocation = errors.New("invalid environment location")

// ValidateLocation checks the request and returns the normalised location, or nil to clear.
func ValidateLocation(req LocationRequest) (*Location, error) {
	if req.Latitude == nil && req.Longitude == nil {
		return nil, nil
	}
	if req.Latitude == nil || req.Longitude == nil {
		return nil, ErrInvalidLocation
	}
	lat, lng := *req.Latitude, *req.Longitude
	if math.IsNaN(lat) || math.IsInf(lat, 0) || math.IsNaN(lng) || math.IsInf(lng, 0) {
		return nil, ErrInvalidLocation
	}
	if lat < -90 || lat > 90 || lng < -180 || lng > 180 {
		return nil, ErrInvalidLocation
	}
	label := strings.TrimSpace(req.Label)
	if len([]rune(label)) > maxLocationLabelLen {
		return nil, ErrInvalidLocation
	}
	return &Location{Latitude: lat, Longitude: lng, Label: label}, nil
}

// locationsByEnv loads every stored location in one query so a list does not run one per row.
func (s *Service) locationsByEnv(ctx context.Context) (map[string]*Location, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT environment_id, latitude, longitude, label FROM environment_locations LIMIT 1000`)
	if err != nil {
		return nil, fmt.Errorf("querying environment locations: %w", err)
	}
	defer func() { logCloseErr(rows.Close()) }()
	out := map[string]*Location{}
	for rows.Next() {
		var id string
		var loc Location
		if err := rows.Scan(&id, &loc.Latitude, &loc.Longitude, &loc.Label); err != nil {
			return nil, fmt.Errorf("scanning environment location: %w", err)
		}
		out[id] = &loc
	}
	return out, rows.Err()
}

// locationFor returns one environment's location, or nil when none is set.
func (s *Service) locationFor(ctx context.Context, id string) (*Location, error) {
	var loc Location
	err := s.db.QueryRowContext(ctx, `SELECT latitude, longitude, label FROM environment_locations WHERE environment_id = ?`, id).
		Scan(&loc.Latitude, &loc.Longitude, &loc.Label)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("querying environment location %s: %w", id, err)
	}
	return &loc, nil
}

// SetLocation stores loc for the environment, or removes the row when loc is nil.
func (s *Service) SetLocation(ctx context.Context, id string, loc *Location) error {
	if loc == nil {
		if _, err := s.db.ExecContext(ctx, `DELETE FROM environment_locations WHERE environment_id = ?`, id); err != nil {
			return fmt.Errorf("clearing environment location %s: %w", id, err)
		}
		return nil
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO environment_locations (environment_id, latitude, longitude, label)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(environment_id) DO UPDATE SET
			latitude = excluded.latitude, longitude = excluded.longitude,
			label = excluded.label, updated_at = datetime('now')`,
		id, loc.Latitude, loc.Longitude, loc.Label)
	if err != nil {
		return fmt.Errorf("saving environment location %s: %w", id, err)
	}
	return nil
}

// HandleSetLocation sets or clears an environment's map location.
func (h *Handler) HandleSetLocation(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	id := chi.URLParam(r, "id")

	var req LocationRequest
	if err := response.DecodeBody(r, &req); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	loc, err := ValidateLocation(req)
	if err != nil {
		response.BadRequestCode(w, r, ErrEnvInvalidLocation)
		return
	}

	existing, err := h.service.ByID(r.Context(), id)
	if err != nil {
		h.app.Logger.Error("failed to load environment for location", "id", id, "error", err)
		response.InternalErrorCause(w, r, i18n.ErrInternalServer, err)
		return
	}
	if existing == nil {
		response.NotFoundCode(w, r, i18n.ErrEnvNotFound)
		return
	}
	if err := h.service.SetLocation(r.Context(), id, loc); err != nil {
		h.app.Logger.Error("failed to save environment location", "id", id, "error", err)
		response.InternalErrorCause(w, r, ErrEnvLocationSaveFail, err)
		return
	}

	entry := audit.Entry{Action: "update", EntityType: "environment", EntityID: id, EntityName: existing.Name}
	h.app.AuditLog.Log(r, entry)
	response.OK(w, loc)
}
