// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package inappnotifications

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	coreauth "github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/notifyprefs"
	"github.com/therealmcsparrow/mcharbor/core/response"
)

// maxPreferenceItems caps one update body; the catalog is far smaller, so a larger body is a mistake or abuse.
const maxPreferenceItems = 300

// PolicyItem is one catalog item with the administrator's setting.
type PolicyItem struct {
	Key            string `json:"key"`
	Action         string `json:"action"`
	Enabled        bool   `json:"enabled"`
	UserChangeable bool   `json:"userChangeable"`
}

// PolicyArea groups the items of one area.
type PolicyArea struct {
	Key   string       `json:"key"`
	Items []PolicyItem `json:"items"`
}

// PolicyResponse is the whole policy in catalog order.
type PolicyResponse struct {
	Areas []PolicyArea `json:"areas"`
}

// PolicyUpdateItem changes one item; userChangeable is ignored while the item is off.
type PolicyUpdateItem struct {
	Item           string `json:"item"`
	Enabled        bool   `json:"enabled"`
	UserChangeable *bool  `json:"userChangeable,omitempty"`
}

// PolicyUpdateRequest is the body of PUT /notifications/policy.
type PolicyUpdateRequest struct {
	Items []PolicyUpdateItem `json:"items"`
}

// PreferenceItem is one catalog item as the signed-in user sees it: Enabled is
// the effective result, so the UI never recomputes the policy rules.
type PreferenceItem struct {
	Key           string `json:"key"`
	Action        string `json:"action"`
	PolicyEnabled bool   `json:"policyEnabled"`
	Changeable    bool   `json:"changeable"`
	Enabled       bool   `json:"enabled"`
}

// PreferenceArea groups the items of one area.
type PreferenceArea struct {
	Key   string           `json:"key"`
	Items []PreferenceItem `json:"items"`
}

// PreferencesResponse is the user's view of every item.
type PreferencesResponse struct {
	Areas []PreferenceArea `json:"areas"`
}

// PreferenceUpdateItem is one choice of the user.
type PreferenceUpdateItem struct {
	Item    string `json:"item"`
	Enabled bool   `json:"enabled"`
}

// PreferencesUpdateRequest is the body of PUT /profile/notification-preferences.
type PreferencesUpdateRequest struct {
	Items []PreferenceUpdateItem `json:"items"`
}

// PolicyView returns the catalog joined with the stored policy.
func (s *Service) PolicyView(ctx context.Context) (PolicyResponse, error) {
	policies, err := notifyprefs.NewStore(s.db).Policies(ctx)
	if err != nil {
		return PolicyResponse{}, err
	}
	return buildPolicyView(policies), nil
}

func buildPolicyView(policies map[string]notifyprefs.Policy) PolicyResponse {
	out := PolicyResponse{Areas: []PolicyArea{}}
	for _, area := range notifyprefs.Catalog() {
		pa := PolicyArea{Key: area.Key, Items: []PolicyItem{}}
		for _, action := range area.Actions {
			key := notifyprefs.Key(area.Key, action)
			p, ok := policies[key]
			if !ok {
				p = notifyprefs.DefaultPolicy
			}
			pa.Items = append(pa.Items, PolicyItem{Key: key, Action: action, Enabled: p.Enabled, UserChangeable: p.UserChangeable})
		}
		out.Areas = append(out.Areas, pa)
	}
	return out
}

func buildPreferencesView(policies map[string]notifyprefs.Policy, prefs map[string]bool) PreferencesResponse {
	out := PreferencesResponse{Areas: []PreferenceArea{}}
	for _, area := range notifyprefs.Catalog() {
		pa := PreferenceArea{Key: area.Key, Items: []PreferenceItem{}}
		for _, action := range area.Actions {
			key := notifyprefs.Key(area.Key, action)
			p, ok := policies[key]
			if !ok {
				p = notifyprefs.DefaultPolicy
			}
			var pref *bool
			if v, set := prefs[key]; set {
				pref = &v
			}
			pa.Items = append(pa.Items, PreferenceItem{
				Key: key, Action: action, PolicyEnabled: p.Enabled,
				Changeable: p.Enabled && p.UserChangeable,
				Enabled:    notifyprefs.Effective(p, pref),
			})
		}
		out.Areas = append(out.Areas, pa)
	}
	return out
}

// HandlePolicyGet returns the notification policy for the Settings screen.
func (h *Handler) HandlePolicyGet(w http.ResponseWriter, r *http.Request) {
	view, err := h.service.PolicyView(r.Context())
	if err != nil {
		h.app.Logger.Error("notification policy: load error", "error", err)
		response.InternalErrorCause(w, r, ErrNotifyPrefLoadFailed, err)
		return
	}
	response.OK(w, view)
}

// HandlePolicyPut saves policy changes and audits them with the changed items.
func (h *Handler) HandlePolicyPut(w http.ResponseWriter, r *http.Request) {
	var req PolicyUpdateRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil || len(req.Items) > maxPreferenceItems {
		response.BadRequestCode(w, r, i18n.ErrInvalidBody)
		return
	}
	changes := make([]notifyprefs.PolicyChange, 0, len(req.Items))
	for _, it := range req.Items {
		changes = append(changes, notifyprefs.PolicyChange{Item: it.Item, Enabled: it.Enabled, UserChangeable: it.UserChangeable})
	}
	store := notifyprefs.NewStore(h.service.db)
	if err := store.SavePolicies(r.Context(), changes); err != nil {
		if errors.Is(err, notifyprefs.ErrUnknownItem) {
			response.BadRequestCode(w, r, ErrNotifyPrefUnknownItem)
			return
		}
		h.app.Logger.Error("notification policy: save error", "error", err)
		response.InternalErrorCause(w, r, ErrNotifyPrefSaveFailed, err)
		return
	}
	h.app.AuditLog.Log(r, audit.Entry{
		Action:     "notification_policy.update",
		EntityType: "notification_policy",
		EntityName: "In-app notifications",
		Details:    fmt.Sprintf("Notification policy updated for %d item(s)", len(changes)),
	})
	h.HandlePolicyGet(w, r)
}

// HandlePreferencesGet returns the caller's effective view of every item.
func (h *Handler) HandlePreferencesGet(w http.ResponseWriter, r *http.Request) {
	user := coreauth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrAuthRequired)
		return
	}
	store := notifyprefs.NewStore(h.service.db)
	policies, err := store.Policies(r.Context())
	if err == nil {
		var prefs map[string]bool
		if prefs, err = store.Preferences(r.Context(), user.ID); err == nil {
			response.OK(w, buildPreferencesView(policies, prefs))
			return
		}
	}
	h.app.Logger.Error("notification preferences: load error", "error", err, "userId", user.ID)
	response.InternalErrorCause(w, r, ErrNotifyPrefLoadFailed, err)
}

// HandlePreferencesPut saves the caller's choices; items off or locked by the policy are refused.
func (h *Handler) HandlePreferencesPut(w http.ResponseWriter, r *http.Request) {
	user := coreauth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrAuthRequired)
		return
	}
	var req PreferencesUpdateRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil || len(req.Items) > maxPreferenceItems {
		response.BadRequestCode(w, r, i18n.ErrInvalidBody)
		return
	}
	changes := make([]notifyprefs.PreferenceChange, 0, len(req.Items))
	for _, it := range req.Items {
		changes = append(changes, notifyprefs.PreferenceChange{Item: it.Item, Enabled: it.Enabled})
	}
	if err := notifyprefs.NewStore(h.service.db).SavePreferences(r.Context(), user.ID, changes); err != nil {
		switch {
		case errors.Is(err, notifyprefs.ErrUnknownItem):
			response.BadRequestCode(w, r, ErrNotifyPrefUnknownItem)
		case errors.Is(err, notifyprefs.ErrItemDisabled):
			response.ConflictCode(w, r, ErrNotifyPrefItemDisabled)
		case errors.Is(err, notifyprefs.ErrItemLocked):
			response.ConflictCode(w, r, ErrNotifyPrefItemLocked)
		default:
			h.app.Logger.Error("notification preferences: save error", "error", err, "userId", user.ID)
			response.InternalErrorCause(w, r, ErrNotifyPrefSaveFailed, err)
		}
		return
	}
	h.HandlePreferencesGet(w, r)
}

// startItemKeyBackfill stamps notifications written before migration 149 with
// their item key in the background, so a large inbox never delays startup.
func (h *Handler) startItemKeyBackfill() {
	// goroutine lifecycle: one bounded pass that ends when the backfill finishes or the 10 minute timeout fires.
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		n, err := notifyprefs.BackfillItemKeys(ctx, h.service.db)
		if err != nil {
			h.app.Logger.Error("notification preferences: backfill failed", "error", err)
			return
		}
		if n > 0 {
			h.app.Logger.Info("notification preferences: backfilled item keys", "rows", n)
		}
	}()
}
