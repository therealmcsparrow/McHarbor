// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

// callTimeout stays under the host's 10 s fetch budget.
const callTimeout = 9 * time.Second

const maxBody = 64 << 10

// request is what the host sends. Credentials is the source's vault secret: the machine
// identity's {"client_id","client_secret"} as JSON. It is never logged.
type request struct {
	Config      map[string]string `json:"config"`
	Credentials string            `json:"credentials"`
	Path        string            `json:"path"`
	Field       string            `json:"field"`
}

type handler struct {
	client *infisicalClient
}

// handleGet resolves <folder>/<NAME> in the configured project and environment.
func (h *handler) handleGet(w http.ResponseWriter, r *http.Request) {
	req, cfg, id, ok := decode(w, r)
	if !ok {
		return
	}
	folder, name, ok := splitRef(cfg.secretPath, req.Path)
	if !ok {
		reply(w, http.StatusBadRequest, "invalid_path", nil)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), callTimeout)
	defer cancel()
	token, err := h.client.login(ctx, cfg, id)
	if err != nil {
		failErr(w, "login", err)
		return
	}
	value, err := h.client.secret(ctx, cfg, token, folder, name)
	if err != nil {
		failErr(w, "read", err)
		return
	}
	if req.Field != "" {
		if value, err = jsonField(value, req.Field); err != nil {
			failErr(w, "field", err)
			return
		}
	}
	reply(w, http.StatusOK, "", map[string]string{"value": value})
}

// handleTest signs the machine identity in.
func (h *handler) handleTest(w http.ResponseWriter, r *http.Request) {
	_, cfg, id, ok := decode(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), callTimeout)
	defer cancel()
	if _, err := h.client.login(ctx, cfg, id); err != nil {
		failErr(w, "test", err)
		return
	}
	reply(w, http.StatusOK, "", map[string]bool{"ok": true})
}

func decode(w http.ResponseWriter, r *http.Request) (request, infisicalConfig, machineIdentity, bool) {
	var req request
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(&req); err != nil {
		reply(w, http.StatusBadRequest, "invalid_body", nil)
		return req, infisicalConfig{}, machineIdentity{}, false
	}
	var id machineIdentity
	if err := json.Unmarshal([]byte(req.Credentials), &id); err != nil || id.ClientID == "" || id.ClientSecret == "" {
		reply(w, http.StatusBadRequest, "invalid_credentials", nil)
		return req, infisicalConfig{}, machineIdentity{}, false
	}
	cfg, err := parseConfig(req.Config)
	if errors.Is(err, errInsecureHTTP) {
		reply(w, http.StatusBadRequest, "insecure_http_refused", nil)
		return req, infisicalConfig{}, machineIdentity{}, false
	}
	if err != nil {
		reply(w, http.StatusBadRequest, "invalid_config", nil)
		return req, infisicalConfig{}, machineIdentity{}, false
	}
	return req, cfg, id, true
}

// splitRef turns a reference path into the folder below the configured base and the secret name.
func splitRef(base, p string) (string, string, bool) {
	if p == "" || strings.HasPrefix(p, "/") || len(p) > 512 {
		return "", "", false
	}
	segs := strings.Split(p, "/")
	for _, s := range segs {
		if s == "" || s == "." || s == ".." {
			return "", "", false
		}
	}
	folder := strings.TrimRight(base, "/") + "/" + strings.Join(segs[:len(segs)-1], "/")
	if folder != "/" {
		folder = strings.TrimRight(folder, "/")
	}
	return folder, segs[len(segs)-1], true
}

// jsonField reads one key of a secret whose value is a JSON object.
func jsonField(value, field string) (string, error) {
	var m map[string]any
	if err := json.Unmarshal([]byte(value), &m); err != nil {
		return "", errNotFound
	}
	v, ok := m[field]
	if !ok {
		return "", errNotFound
	}
	if s, ok := v.(string); ok {
		return s, nil
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return "", errNotFound
	}
	return string(raw), nil
}

// failErr maps a client error onto a status and a fixed code; Infisical's own text never leaves.
func failErr(w http.ResponseWriter, op string, err error) {
	var ue *upstreamError
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		reply(w, http.StatusGatewayTimeout, "timeout", nil)
	case errors.Is(err, errNotFound):
		reply(w, http.StatusNotFound, "not_found", nil)
	case errors.Is(err, errDenied):
		reply(w, http.StatusForbidden, "denied", nil)
	case errors.As(err, &ue):
		slog.Warn("secrets-infisical: upstream refused", "op", op, "status", ue.status)
		reply(w, http.StatusBadGateway, "upstream_error", nil)
	default:
		slog.Warn("secrets-infisical: call failed", "op", op)
		reply(w, http.StatusBadGateway, "unreachable", nil)
	}
}

func reply(w http.ResponseWriter, status int, code string, data any) {
	body := map[string]any{"success": code == ""}
	if code == "" {
		body["data"] = data
	} else {
		body["code"], body["error"] = "secrets_infisical."+code, code
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		slog.Warn("secrets-infisical: writing a response", "error", err)
	}
}
