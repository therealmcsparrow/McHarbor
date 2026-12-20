// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

// The CLI routes. Each names the channel with ?channel=, and plugin.yaml gates every one on
// usePermission; the host checks that key again before it hands over the channel's config.
const (
	routeTest        = "/api/jsm/test"
	routeCloudID     = "/api/jsm/cloud-id"
	routeTransitions = "/api/jsm/transitions"
)

// errNotCloud refuses a Cloud ID lookup on a Data Center site, which has none.
var errNotCloud = errors.New("the channel is not a Jira Cloud site")

// issueKey is a Jira issue key; anything else never reaches a vendor URL.
var issueKey = regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,49}-[1-9][0-9]{0,9}$`)

// cliHandler serves the CLI routes. comms is read per request, because the routes are registered
// before Init hands the plugin its host context.
type cliHandler struct {
	comms  func() any
	client *Client
	logErr func(msg string, args ...any)
}

// RegisterRoutes mounts the read-only diagnostics the mcharbor CLI drives, with literal paths
// because plugin dev validate reads them; inbound webhooks still use the host's incident-webhook route.
func (p *JSMPlugin) RegisterRoutes(reg plugin.Registry) error {
	h := &cliHandler{comms: func() any { return p.host.Comms }, client: NewClient(nil), logErr: p.logError}
	reg.Protected(http.MethodGet, "/api/jsm/test", h.handleTest)
	reg.Protected(http.MethodGet, "/api/jsm/cloud-id", h.handleCloudID)
	reg.Protected(http.MethodGet, "/api/jsm/transitions", h.handleTransitions)
	return nil
}

// config reads the ?channel= channel's config for the caller, answering the refusal itself.
func (h *cliHandler) config(w http.ResponseWriter, r *http.Request) (string, jsmConfig, bool) {
	channelID := strings.TrimSpace(r.URL.Query().Get("channel"))
	if channelID == "" {
		refuse(w, r, http.StatusBadRequest, codeChannelRequired)
		return "", jsmConfig{}, false
	}
	raw, err := readChannelConfig(r.Context(), h.comms(), channelID)
	if err == nil {
		var cfg jsmConfig
		cfg, err = parseConfig(raw)
		if err != nil {
			err = configError(err)
		}
		if err == nil {
			return channelID, cfg, true
		}
	}
	h.failed(w, r, "reading the channel", channelID, err)
	return "", jsmConfig{}, false
}

func (h *cliHandler) failed(w http.ResponseWriter, r *http.Request, msg, channelID string, err error) {
	if h.logErr != nil {
		h.logErr("comm-jira-service-management: "+msg, "channel_id", channelID, "error", err)
	}
	fail(w, r, err)
}

// handleTest runs the same read-only Test the channel form's Test connection button runs.
func (h *cliHandler) handleTest(w http.ResponseWriter, r *http.Request) {
	channelID, cfg, ok := h.config(w, r)
	if !ok {
		return
	}
	if err := h.client.runTest(r.Context(), cfg); err != nil {
		h.failed(w, r, "testing the channel", channelID, err)
		return
	}
	respondOK(w, map[string]any{"channelId": channelID, "ok": true, "mode": cfg.Mode})
}

// handleCloudID reports the site's Cloud ID and whether the channel already carries it.
func (h *cliHandler) handleCloudID(w http.ResponseWriter, r *http.Request) {
	channelID, cfg, ok := h.config(w, r)
	if !ok {
		return
	}
	if cfg.Deployment != "cloud" {
		h.failed(w, r, "detecting the Cloud ID", channelID, errNotCloud)
		return
	}
	id, err := h.client.detectCloudID(r.Context(), cfg)
	if err != nil {
		h.failed(w, r, "detecting the Cloud ID", channelID, err)
		return
	}
	respondOK(w, map[string]any{
		"channelId": channelID, "cloudId": id, "configured": cfg.CloudID, "matches": cfg.CloudID == id,
	})
}

// transitionView is one row of `jsm transitions`; resolve marks the one Resolve would apply.
type transitionView struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	To      string `json:"to"`
	Resolve bool   `json:"resolve"`
}

// handleTransitions lists the agent transitions available from an issue's current status, so an
// operator can pick the Resolve transition name the channel needs.
func (h *cliHandler) handleTransitions(w http.ResponseWriter, r *http.Request) {
	key := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("issue")))
	if !issueKey.MatchString(key) {
		refuse(w, r, http.StatusBadRequest, codeIssueRequired)
		return
	}
	channelID, cfg, ok := h.config(w, r)
	if !ok {
		return
	}
	list, err := h.client.transitions(r.Context(), cfg, key)
	if err != nil {
		h.failed(w, r, "listing transitions", channelID, err)
		return
	}
	out := make([]transitionView, 0, len(list))
	for _, t := range list {
		out = append(out, transitionView{
			ID: sanitize(t.ID), Name: sanitize(t.Name), To: sanitize(t.To.Name),
			Resolve: strings.EqualFold(t.Name, cfg.ResolveTransition),
		})
	}
	respondOK(w, out)
}

// runTest is Test on an already parsed config.
func (c *Client) runTest(ctx context.Context, cfg jsmConfig) error {
	if cfg.Mode == "alerts" {
		return c.testAlerts(ctx, cfg)
	}
	return c.testRequest(ctx, cfg)
}
