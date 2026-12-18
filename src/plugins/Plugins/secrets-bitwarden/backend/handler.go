// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"
)

// callTimeout stays under the host's 10 s fetch budget.
const callTimeout = 9 * time.Second

const maxBody = 64 << 10

// request is what the host sends. Credentials is the machine account's access token, never logged.
type request struct {
	Config      map[string]string `json:"config"`
	Credentials string            `json:"credentials"`
	Path        string            `json:"path"`
	Field       string            `json:"field"`
}

type handler struct {
	client *bwClient
}

// handleGet reads secret <path> (its id) and answers the decrypted value, key or note.
func (h *handler) handleGet(w http.ResponseWriter, r *http.Request) {
	req, cfg, tok, ok := decode(w, r)
	if !ok {
		return
	}
	if !secretIDRe.MatchString(req.Path) {
		reply(w, http.StatusBadRequest, "invalid_path", nil)
		return
	}
	field := req.Field
	if field == "" {
		field = "value"
	}
	if field != "value" && field != "key" && field != "note" {
		reply(w, http.StatusBadRequest, "invalid_field", nil)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), callTimeout)
	defer cancel()
	s, err := h.client.login(ctx, cfg, tok)
	if err != nil {
		failErr(w, "login", err)
		return
	}
	value, err := h.client.secret(ctx, cfg, s, req.Path, field)
	if err != nil {
		failErr(w, "read", err)
		return
	}
	reply(w, http.StatusOK, "", map[string]string{"value": value})
}

// handleTest signs the machine account in and opens its organization key.
func (h *handler) handleTest(w http.ResponseWriter, r *http.Request) {
	_, cfg, tok, ok := decode(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), callTimeout)
	defer cancel()
	if _, err := h.client.login(ctx, cfg, tok); err != nil {
		failErr(w, "test", err)
		return
	}
	reply(w, http.StatusOK, "", map[string]bool{"ok": true})
}

func decode(w http.ResponseWriter, r *http.Request) (request, bwConfig, accessToken, bool) {
	var req request
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(&req); err != nil {
		reply(w, http.StatusBadRequest, "invalid_body", nil)
		return req, bwConfig{}, accessToken{}, false
	}
	tok, err := parseAccessToken(req.Credentials)
	if err != nil {
		reply(w, http.StatusBadRequest, "invalid_credentials", nil)
		return req, bwConfig{}, accessToken{}, false
	}
	cfg, err := parseConfig(req.Config)
	if errors.Is(err, errInsecureHTTP) {
		reply(w, http.StatusBadRequest, "insecure_http_refused", nil)
		return req, bwConfig{}, accessToken{}, false
	}
	if err != nil {
		reply(w, http.StatusBadRequest, "invalid_config", nil)
		return req, bwConfig{}, accessToken{}, false
	}
	return req, cfg, tok, true
}

// failErr maps a client error onto a status and a fixed code; Bitwarden's own text never leaves.
func failErr(w http.ResponseWriter, op string, err error) {
	var ue *upstreamError
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		reply(w, http.StatusGatewayTimeout, "timeout", nil)
	case errors.Is(err, errNotFound):
		reply(w, http.StatusNotFound, "not_found", nil)
	case errors.Is(err, errDenied):
		reply(w, http.StatusForbidden, "denied", nil)
	case errors.Is(err, errCrypto):
		slog.Warn("secrets-bitwarden: a value did not decrypt", "op", op)
		reply(w, http.StatusBadGateway, "decrypt_failed", nil)
	case errors.As(err, &ue):
		slog.Warn("secrets-bitwarden: upstream refused", "op", op, "status", ue.status)
		reply(w, http.StatusBadGateway, "upstream_error", nil)
	default:
		slog.Warn("secrets-bitwarden: call failed", "op", op)
		reply(w, http.StatusBadGateway, "unreachable", nil)
	}
}

func reply(w http.ResponseWriter, status int, code string, data any) {
	body := map[string]any{"success": code == ""}
	if code == "" {
		body["data"] = data
	} else {
		body["code"], body["error"] = "secrets_bitwarden."+code, code
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		slog.Warn("secrets-bitwarden: writing a response", "error", err)
	}
}
