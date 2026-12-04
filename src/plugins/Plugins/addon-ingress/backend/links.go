// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"net/http"

	"github.com/therealmcsparrow/mcharbor-addons/plugins/addon-ingress/backend/internal/i18n"
	"github.com/therealmcsparrow/mcharbor-addons/plugins/addon-ingress/backend/internal/response"
)

// ServiceLink is one row of the service-link-source contract: a named URL the host
// lists beside the links containers declare through labels.
type ServiceLink struct {
	Name          string `json:"name"`
	URL           string `json:"url"`
	EnvironmentID string `json:"environmentId"`
	// ContainerID is set when the route's target names a container of the environment, so the host
	// launcher shows the link under that container.
	ContainerID string `json:"containerId,omitempty"`
}

// ServiceLinks lists the published hostnames of one environment as launcher links. Caddy serves
// every route over HTTPS, so the scheme is fixed; the route's path prefix is kept so a
// sub-path publication opens where it lives. ids maps a container name to its id; a target that is
// not in it (a Swarm service name, a stopped-and-removed container) leaves the link ungrouped.
func (s *Service) ServiceLinks(routes []Route, ids map[string]string) []ServiceLink {
	out := make([]ServiceLink, 0, len(routes))
	for _, r := range routes {
		label := r.Host + r.PathPrefix
		out = append(out, ServiceLink{Name: label, URL: "https://" + label, EnvironmentID: r.EnvironmentID, ContainerID: ids[r.Target]})
	}
	return out
}

// HandleServiceLinks answers the service-link-source declaration. GET /api/ingress/links?env=
func (h *Handler) HandleServiceLinks(w http.ResponseWriter, r *http.Request) {
	envID, ok := h.guard(w, r)
	if !ok {
		return
	}
	routes, err := h.svc.st.routes(r.Context(), envID)
	if err != nil {
		h.fail(w, r, err, i18n.ErrListFailed, "ingress service links failed", "env", envID)
		return
	}
	// The join is best effort: a Docker failure must not hide the links, they just stay ungrouped.
	ids, err := h.svc.eng.ContainerIDs(r.Context(), envID)
	if err != nil {
		h.log("ingress service links: container ids not read", "env", envID, "error", err)
		ids = nil
	}
	response.OK(w, h.svc.ServiceLinks(routes, ids))
}
