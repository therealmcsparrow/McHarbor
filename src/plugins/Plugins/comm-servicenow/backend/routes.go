// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

// The CLI routes. Each names the channel with ?channel=, and plugin.yaml gates every one on
// usePermission; the host checks that key again before it hands over the channel's config.
const (
	routeTest      = "/api/servicenow/test"
	routeProbe     = "/api/servicenow/probe"
	routeIncidents = "/api/servicenow/incidents"
)

// errEventMode refuses an incident listing on a channel that sends Event Management events.
var errEventMode = errors.New("the channel is in event mode")

// incidentsMax bounds one listing; the CLI is for a look, the host's ticket data is the record.
const incidentsMax = 200

// cliHandler serves the CLI routes. comms is read per request, because the routes are registered
// before Init hands the plugin its host context.
type cliHandler struct {
	comms  func() any
	client *Client
	logErr func(msg string, args ...any)
}

// RegisterRoutes mounts the read-only diagnostics the mcharbor CLI drives, with literal paths
// because plugin dev validate reads them; the host still owns the channel CRUD and the inbound webhook route.
func (p *ServiceNowPlugin) RegisterRoutes(reg plugin.Registry) error {
	h := &cliHandler{comms: func() any { return p.host.Comms }, client: NewClient(nil), logErr: p.logError}
	reg.Protected(http.MethodGet, "/api/servicenow/test", h.handleTest)
	reg.Protected(http.MethodGet, "/api/servicenow/probe", h.handleProbe)
	reg.Protected(http.MethodGet, "/api/servicenow/incidents", h.handleIncidents)
	return nil
}

// config reads the ?channel= channel's config for the caller, answering the refusal itself.
func (h *cliHandler) config(w http.ResponseWriter, r *http.Request) (string, snConfig, bool) {
	channelID := strings.TrimSpace(r.URL.Query().Get("channel"))
	if channelID == "" {
		refuse(w, r, http.StatusBadRequest, codeChannelRequired)
		return "", snConfig{}, false
	}
	raw, err := readChannelConfig(r.Context(), h.comms(), channelID)
	if err == nil {
		var cfg snConfig
		if cfg, err = parseConfig(raw); err == nil {
			return channelID, cfg, true
		}
	}
	h.failed(w, r, "reading the channel", channelID, err)
	return "", snConfig{}, false
}

func (h *cliHandler) failed(w http.ResponseWriter, r *http.Request, msg, channelID string, err error) {
	if h.logErr != nil {
		h.logErr("comm-servicenow: "+msg, "channel_id", channelID, "error", err)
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
	respondOK(w, map[string]any{"channelId": channelID, "ok": true, "mode": cfg.Mode})
}

// handleProbe reports the correlation_id length and whether the close_code choice is active,
// rather than only whether they pass.
func (h *cliHandler) handleProbe(w http.ResponseWriter, r *http.Request) {
	channelID, cfg, ok := h.config(w, r)
	if !ok {
		return
	}
	rep, err := h.client.probe(r.Context(), cfg)
	if err != nil {
		h.failed(w, r, "probing the instance", channelID, err)
		return
	}
	respondOK(w, rep)
}

// incidentView is one row of `servicenow incidents`.
type incidentView struct {
	Number   string `json:"number"`
	SysID    string `json:"sysId"`
	State    string `json:"state"`
	Assignee string `json:"assignee"`
	Updated  string `json:"updated"`
	URL      string `json:"url"`
}

// handleIncidents lists the open incidents McHarbor opened on this instance, newest first, with
// their state in the host's vocabulary.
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
	if cfg.Mode == modeEvent {
		h.failed(w, r, "listing incidents", channelID, errEventMode)
		return
	}
	rows, err := h.client.openIncidents(r.Context(), cfg, limit)
	if err != nil {
		h.failed(w, r, "listing incidents", channelID, err)
		return
	}
	out := make([]incidentView, 0, len(rows))
	for _, i := range rows {
		out = append(out, incidentView{
			Number: sanitize(i.Number), SysID: sanitize(i.SysID), State: string(mapState(i.State)),
			Assignee: sanitize(i.AssignedTo), Updated: sanitize(i.UpdatedOn), URL: h.client.ref(cfg, i).URL,
		})
	}
	respondOK(w, out)
}

// openIncidents lists the active incidents carrying McHarbor's correlation display.
func (c *Client) openIncidents(ctx context.Context, cfg snConfig, limit int) ([]snIncident, error) {
	v := url.Values{
		"sysparm_query":                  {"correlation_display=" + correlationDisplay + "^active=true^ORDERBYDESCsys_updated_on"},
		"sysparm_fields":                 {incidentFields},
		"sysparm_exclude_reference_link": {"true"},
		"sysparm_limit":                  {strconv.Itoa(limit)},
	}
	var out struct {
		Result []snIncident `json:"result"`
	}
	if err := c.doJSON(ctx, cfg, http.MethodGet, "/api/now/table/incident?"+v.Encode(), nil, &out); err != nil {
		return nil, err
	}
	return out.Result, nil
}
