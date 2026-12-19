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

// callTimeout stays under the host's 10 s fetch budget, so the plugin answers with its own
// timeout code rather than the host abandoning the call.
const callTimeout = 9 * time.Second

const maxBody = 64 << 10

// request is the body the host sends to both routes. Credentials is the plaintext of the
// source's vault secret: a token, or an AppRole as {"role_id","secret_id"}. It is never logged.
type request struct {
	Config      map[string]string `json:"config"`
	Credentials string            `json:"credentials"`
	Path        string            `json:"path"`
	Field       string            `json:"field"`
}

type handler struct {
	client *vaultClient
}

func newHandler(c *vaultClient) *handler { return &handler{client: c} }

// handleGet reads one KV v2 secret and answers {value}.
func (h *handler) handleGet(w http.ResponseWriter, r *http.Request) {
	req, cfg, ok := decode(w, r)
	if !ok {
		return
	}
	if !validPath(req.Path) {
		fail(w, http.StatusBadRequest, "invalid_path")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), callTimeout)
	defer cancel()
	token, err := h.client.login(ctx, cfg, req.Credentials)
	if err != nil {
		failErr(w, "login", err)
		return
	}
	data, err := h.client.read(ctx, cfg, token, req.Path)
	if err != nil {
		failErr(w, "read", err)
		return
	}
	value, err := pick(data, req.Field)
	if err != nil {
		failErr(w, "field", err)
		return
	}
	ok200(w, map[string]string{"value": value})
}

// handleTest signs in and, for a token, looks the token up, proving address and login.
func (h *handler) handleTest(w http.ResponseWriter, r *http.Request) {
	req, cfg, ok := decode(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), callTimeout)
	defer cancel()
	token, err := h.client.login(ctx, cfg, req.Credentials)
	if err == nil {
		err = h.client.lookupSelf(ctx, cfg, token)
	}
	if err != nil {
		failErr(w, "test", err)
		return
	}
	ok200(w, map[string]bool{"ok": true})
}

func decode(w http.ResponseWriter, r *http.Request) (request, vaultConfig, bool) {
	var req request
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(&req); err != nil {
		fail(w, http.StatusBadRequest, "invalid_body")
		return req, vaultConfig{}, false
	}
	if strings.TrimSpace(req.Credentials) == "" {
		fail(w, http.StatusBadRequest, "credentials_missing")
		return req, vaultConfig{}, false
	}
	cfg, err := parseConfig(req.Config)
	if errors.Is(err, errInsecureHTTP) {
		fail(w, http.StatusBadRequest, "insecure_http_refused")
		return req, vaultConfig{}, false
	}
	if err != nil {
		fail(w, http.StatusBadRequest, "invalid_config")
		return req, vaultConfig{}, false
	}
	return req, cfg, true
}

func validPath(p string) bool {
	if p == "" || strings.HasPrefix(p, "/") || len(p) > 512 {
		return false
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
	}
	return true
}

// failErr maps a client error onto a status and a fixed code. Only the code leaves the plugin;
// the error itself is logged without the response body Vault sent.
func failErr(w http.ResponseWriter, op string, err error) {
	var ue *upstreamError
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		fail(w, http.StatusGatewayTimeout, "timeout")
	case errors.Is(err, errNotFound):
		fail(w, http.StatusNotFound, "not_found")
	case errors.Is(err, errDenied):
		fail(w, http.StatusForbidden, "denied")
	case errors.Is(err, errBadCredentials):
		fail(w, http.StatusBadRequest, "invalid_credentials")
	case errors.As(err, &ue):
		slog.Warn("secrets-vault: upstream refused", "op", op, "status", ue.status)
		fail(w, http.StatusBadGateway, "upstream_error")
	default:
		slog.Warn("secrets-vault: call failed", "op", op, "error_type", errorType(err))
		fail(w, http.StatusBadGateway, "unreachable")
	}
}

// errorType names an error's kind without its text, which may echo a URL or a header.
func errorType(err error) string {
	var ue *upstreamError
	switch {
	case errors.As(err, &ue):
		return "upstream"
	case errors.Is(err, context.Canceled):
		return "canceled"
	default:
		return "transport"
	}
}

func ok200(w http.ResponseWriter, data any) {
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": data})
}

func fail(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, map[string]any{"success": false, "code": "secrets_vault." + code, "error": code})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		slog.Warn("secrets-vault: writing a response", "error", err)
	}
}
