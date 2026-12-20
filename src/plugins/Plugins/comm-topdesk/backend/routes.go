// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

// The CLI routes. Each names the channel with ?channel=, and plugin.yaml gates every one on
// usePermission; the host checks that key again before it hands over the channel's config.
const (
	routeTest      = "/api/topdesk/test"
	routeIncidents = "/api/topdesk/incidents"
)

const (
	// incidentsMax bounds one listing; the CLI is for a look, the host's ticket data is the record.
	incidentsMax = 200
	// incidentsScan is how many of the newest open incidents are searched for McHarbor's prefix,
	// because FIQL prefix matching on externalNumber is not available on every tenant.
	incidentsScan = 1000
)

// cliHandler serves the CLI routes. comms is read per request, because the routes are registered
// before Init hands the plugin its host context.
type cliHandler struct {
	comms  func() any
	client *Client
	logErr func(msg string, args ...any)
}

// RegisterRoutes mounts the read-only diagnostics the mcharbor CLI drives, with literal paths
// because plugin dev validate reads them; the host still owns the channel CRUD and the inbound webhook route.
func (p *TopdeskPlugin) RegisterRoutes(reg plugin.Registry) error {
	h := &cliHandler{comms: func() any { return p.host.Comms }, client: NewClient(nil), logErr: p.logError}
	reg.Protected(http.MethodGet, "/api/topdesk/test", h.handleTest)
	reg.Protected(http.MethodGet, "/api/topdesk/incidents", h.handleIncidents)
	return nil
}

// config reads the ?channel= channel's config for the caller, answering the refusal itself.
func (h *cliHandler) config(w http.ResponseWriter, r *http.Request) (string, tdConfig, bool) {
	channelID := strings.TrimSpace(r.URL.Query().Get("channel"))
	if channelID == "" {
		refuse(w, r, http.StatusBadRequest, codeChannelRequired)
		return "", tdConfig{}, false
	}
	raw, err := readChannelConfig(r.Context(), h.comms(), channelID)
	if err == nil {
		var cfg tdConfig
		if cfg, err = parseConfig(raw); err == nil {
			return channelID, cfg, true
		}
	}
	h.failed(w, r, "reading the channel", channelID, err)
	return "", tdConfig{}, false
}

func (h *cliHandler) failed(w http.ResponseWriter, r *http.Request, msg, channelID string, err error) {
	if h.logErr != nil {
		h.logErr("comm-topdesk: "+msg, "channel_id", channelID, "error", err)
	}
	fail(w, r, err)
}

// handleTest runs the same read-only Test the channel form's Test connection button runs.
func (h *cliHandler) handleTest(w http.ResponseWriter, r *http.Request) {
	channelID, cfg, ok := h.config(w, r)
	if !ok {
		return
	}
	if err := h.client.testConfig(r.Context(), cfg); err != nil {
		h.failed(w, r, "testing the channel", channelID, err)
		return
	}
	respondOK(w, map[string]any{"channelId": channelID, "ok": true})
}

// incidentView is one row of `topdesk incidents`.
type incidentView struct {
	Number   string `json:"number"`
	ID       string `json:"id"`
	State    string `json:"state"`
	Status   string `json:"status"`
	Assignee string `json:"assignee"`
	Modified string `json:"modified"`
	URL      string `json:"url"`
}

// handleIncidents lists the open incidents McHarbor opened in TOPdesk, newest first, with their
// state in the host's vocabulary.
func (h *cliHandler) handleIncidents(w http.ResponseWriter, r *http.Request) {
	limit := 50
	if v := strings.TrimSpace(r.URL.Query().Get("limit")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			limit = min(n, incidentsMax)
		}
	}
	channelID, cfg, ok := h.config(w, r)
	if !ok {
		return
	}
	rows, err := h.client.openMcHarborIncidents(r.Context(), cfg, limit)
	if err != nil {
		h.failed(w, r, "listing incidents", channelID, err)
		return
	}
	out := make([]incidentView, 0, len(rows))
	for _, inc := range rows {
		state, assignee := remoteState(inc, cfg.AckStatus)
		status := ""
		if inc.ProcessingStatus != nil {
			status = sanitize(inc.ProcessingStatus.Name)
		}
		out = append(out, incidentView{
			Number: sanitize(inc.Number), ID: sanitize(inc.ID), State: string(state), Status: status,
			Assignee: sanitize(assignee), Modified: sanitize(inc.ModificationDate), URL: cfg.ref(inc).URL,
		})
	}
	respondOK(w, out)
}

// openMcHarborIncidents returns up to limit open incidents whose externalNumber carries
// McHarbor's prefix, among the newest incidentsScan open incidents.
func (c *Client) openMcHarborIncidents(ctx context.Context, cfg tdConfig, limit int) ([]tdIncident, error) {
	rows, err := c.find(ctx, cfg, "closed==false", "creationDate:desc", incidentsScan)
	if err != nil {
		return nil, err
	}
	out := make([]tdIncident, 0, limit)
	for _, inc := range rows {
		if strings.HasPrefix(inc.ExternalNumber, externalPrefix) {
			out = append(out, inc)
			if len(out) == limit {
				break
			}
		}
	}
	return out, nil
}
