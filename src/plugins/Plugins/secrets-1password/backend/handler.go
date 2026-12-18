// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// callTimeout stays under the host's 10 s fetch budget.
const callTimeout = 9 * time.Second

const maxBody = 64 << 10

// opNameRe bounds a vault, item, section or field name inside an op:// reference.
var opNameRe = regexp.MustCompile(`^[A-Za-z0-9_.@:+ -]{1,128}$`)

// request is what the host sends. Credentials is a service-account token or a Connect token,
// depending on the source's mode. It is never logged.
type request struct {
	Config      map[string]string `json:"config"`
	Credentials string            `json:"credentials"`
	Path        string            `json:"path"`
	Field       string            `json:"field"`
}

// opConfig is a source's non-secret settings.
type opConfig struct {
	mode          string
	connectURL    string
	allowLoopback bool
}

// errInsecureHTTP refuses an http:// Connect server the operator did not explicitly allow: the
// Connect token would cross the network in clear.
var errInsecureHTTP = errors.New("an http connect_url needs allow_insecure_http")

func parseConfig(m map[string]string) (opConfig, error) {
	cfg := opConfig{
		mode:          strings.TrimSpace(m["mode"]),
		connectURL:    strings.TrimRight(strings.TrimSpace(m["connect_url"]), "/"),
		allowLoopback: m["allow_loopback"] == "true",
	}
	if cfg.mode == "" {
		cfg.mode = "service_account"
	}
	switch cfg.mode {
	case "service_account":
		return cfg, nil
	case "connect":
		u, err := url.Parse(cfg.connectURL)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil || u.RawQuery != "" {
			return cfg, errors.New("connect_url must be an http(s) URL")
		}
		if u.Scheme == "http" && m["allow_insecure_http"] != "true" {
			return cfg, errInsecureHTTP
		}
		return cfg, nil
	}
	return cfg, errors.New("mode must be service_account or connect")
}

// opRef is ext://<source>/<vault>/<item>[/<section>][#field], with field defaulting to password.
type opRef struct {
	vault, item, section, field string
}

func parseRef(p, field string) (opRef, bool) {
	segs := strings.Split(p, "/")
	if len(segs) < 2 || len(segs) > 3 {
		return opRef{}, false
	}
	if field == "" {
		field = "password"
	}
	ref := opRef{vault: segs[0], item: segs[1], field: field}
	if len(segs) == 3 {
		ref.section = segs[2]
	}
	for _, s := range []string{ref.vault, ref.item, ref.field} {
		if !opNameRe.MatchString(s) || s == "." || s == ".." {
			return opRef{}, false
		}
	}
	if ref.section != "" && (!opNameRe.MatchString(ref.section) || ref.section == "..") {
		return opRef{}, false
	}
	return ref, true
}

// secretReference is the op:// form the SDK resolves.
func (r opRef) secretReference() string {
	if r.section != "" {
		return "op://" + r.vault + "/" + r.item + "/" + r.section + "/" + r.field
	}
	return "op://" + r.vault + "/" + r.item + "/" + r.field
}

type handler struct {
	sa      *serviceAccountResolver
	connect *connectResolver
}

func newHandler() *handler {
	return &handler{sa: &serviceAccountResolver{newClient: newSDKClient}, connect: newConnectResolver()}
}

// handleGet resolves one field of one item.
func (h *handler) handleGet(w http.ResponseWriter, r *http.Request) {
	req, cfg, ok := decode(w, r)
	if !ok {
		return
	}
	ref, ok := parseRef(req.Path, req.Field)
	if !ok {
		reply(w, http.StatusBadRequest, "invalid_path", nil)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), callTimeout)
	defer cancel()
	var value string
	var err error
	if cfg.mode == "connect" {
		value, err = h.connect.resolve(ctx, cfg, req.Credentials, ref)
	} else {
		value, err = h.sa.resolve(ctx, req.Credentials, ref)
	}
	if err != nil {
		failErr(w, "get", err)
		return
	}
	reply(w, http.StatusOK, "", map[string]string{"value": value})
}

// handleTest proves the token by listing vaults.
func (h *handler) handleTest(w http.ResponseWriter, r *http.Request) {
	req, cfg, ok := decode(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), callTimeout)
	defer cancel()
	var err error
	if cfg.mode == "connect" {
		err = h.connect.test(ctx, cfg, req.Credentials)
	} else {
		err = h.sa.test(ctx, req.Credentials)
	}
	if err != nil {
		failErr(w, "test", err)
		return
	}
	reply(w, http.StatusOK, "", map[string]bool{"ok": true})
}

func decode(w http.ResponseWriter, r *http.Request) (request, opConfig, bool) {
	var req request
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(&req); err != nil {
		reply(w, http.StatusBadRequest, "invalid_body", nil)
		return req, opConfig{}, false
	}
	req.Credentials = strings.TrimSpace(req.Credentials)
	if req.Credentials == "" {
		reply(w, http.StatusBadRequest, "credentials_missing", nil)
		return req, opConfig{}, false
	}
	cfg, err := parseConfig(req.Config)
	if errors.Is(err, errInsecureHTTP) {
		reply(w, http.StatusBadRequest, "insecure_http_refused", nil)
		return req, opConfig{}, false
	}
	if err != nil {
		reply(w, http.StatusBadRequest, "invalid_config", nil)
		return req, opConfig{}, false
	}
	return req, cfg, true
}

// failErr maps an error onto a status and a fixed code; 1Password's own text never leaves.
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
		slog.Warn("secrets-1password: connect refused", "op", op, "status", ue.status)
		reply(w, http.StatusBadGateway, "upstream_error", nil)
	default:
		slog.Warn("secrets-1password: call failed", "op", op)
		reply(w, http.StatusBadGateway, "unreachable", nil)
	}
}

func reply(w http.ResponseWriter, status int, code string, data any) {
	body := map[string]any{"success": code == ""}
	if code == "" {
		body["data"] = data
	} else {
		body["code"], body["error"] = "secrets_1password."+code, code
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		slog.Warn("secrets-1password: writing a response", "error", err)
	}
}
