// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// callTimeout stays under the host's 10 s fetch budget.
const callTimeout = 9 * time.Second

const maxBody = 64 << 10

var (
	recordUIDRe = regexp.MustCompile(`^[A-Za-z0-9_-]{16,32}$`)
	fieldNameRe = regexp.MustCompile(`^[A-Za-z0-9_. -]{1,128}$`)
)

// request is what the host sends. Credentials is the device configuration (base64 or JSON)
// Keeper's console generates for a Secrets Manager application. It is never logged.
type request struct {
	Config      map[string]string `json:"config"`
	Credentials string            `json:"credentials"`
	Path        string            `json:"path"`
	Field       string            `json:"field"`
}

type handler struct {
	open ksmFactory
}

// toNotation turns <uid>[/field|/custom_field][#name] into Keeper notation. A standard field
// is named by its type (password, login, url); a custom field by its label.
func toNotation(p, field string) (string, bool) {
	segs := strings.Split(p, "/")
	if len(segs) > 2 || !recordUIDRe.MatchString(segs[0]) {
		return "", false
	}
	selector := "field"
	if len(segs) == 2 {
		if segs[1] != "field" && segs[1] != "custom_field" {
			return "", false
		}
		selector = segs[1]
	}
	if field == "" {
		if selector == "custom_field" {
			return "", false
		}
		field = "password"
	}
	if !fieldNameRe.MatchString(field) {
		return "", false
	}
	return "keeper://" + segs[0] + "/" + selector + "/" + field, true
}

// handleGet resolves one field of one record.
func (h *handler) handleGet(w http.ResponseWriter, r *http.Request) {
	req, ok := decode(w, r)
	if !ok {
		return
	}
	n, ok := toNotation(req.Path, req.Field)
	if !ok {
		reply(w, http.StatusBadRequest, "invalid_path", nil)
		return
	}
	var value string
	err := h.bounded(r.Context(), req.Credentials, func(c ksmClient) error {
		var e error
		value, e = c.notation(n)
		return e
	})
	if err != nil {
		failErr(w, "get", err)
		return
	}
	reply(w, http.StatusOK, "", map[string]string{"value": value})
}

// handleTest opens the device configuration and lists the records shared with it.
func (h *handler) handleTest(w http.ResponseWriter, r *http.Request) {
	req, ok := decode(w, r)
	if !ok {
		return
	}
	if err := h.bounded(r.Context(), req.Credentials, func(c ksmClient) error { return c.list() }); err != nil {
		failErr(w, "test", err)
		return
	}
	reply(w, http.StatusOK, "", map[string]bool{"ok": true})
}

// bounded runs one SDK call under callTimeout. The SDK takes no context, so the call runs in a
// goroutine that ends when the SDK returns (its transport times out on its own); the buffered
// channel never blocks it after the handler has answered.
func (h *handler) bounded(ctx context.Context, config string, fn func(ksmClient) error) error {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		c, err := h.open(config)
		if err == nil {
			err = fn(c)
		}
		done <- err
	}()
	select {
	case <-ctx.Done():
		return errTimeout
	case err := <-done:
		return err
	}
}

func decode(w http.ResponseWriter, r *http.Request) (request, bool) {
	var req request
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(&req); err != nil {
		reply(w, http.StatusBadRequest, "invalid_body", nil)
		return req, false
	}
	if _, err := checkConfig(req.Credentials); err != nil {
		reply(w, http.StatusBadRequest, "invalid_credentials", nil)
		return req, false
	}
	return req, true
}

// failErr maps an error onto a status and a fixed code; Keeper's own text never leaves.
func failErr(w http.ResponseWriter, op string, err error) {
	switch {
	case errors.Is(err, errTimeout):
		reply(w, http.StatusGatewayTimeout, "timeout", nil)
	case errors.Is(err, errNotFound):
		reply(w, http.StatusNotFound, "not_found", nil)
	case errors.Is(err, errDenied):
		reply(w, http.StatusForbidden, "denied", nil)
	case errors.Is(err, errBadConfig):
		reply(w, http.StatusBadRequest, "invalid_credentials", nil)
	default:
		slog.Warn("secrets-keeper: call failed", "op", op)
		reply(w, http.StatusBadGateway, "unreachable", nil)
	}
}

func reply(w http.ResponseWriter, status int, code string, data any) {
	body := map[string]any{"success": code == ""}
	if code == "" {
		body["data"] = data
	} else {
		body["code"], body["error"] = "secrets_keeper."+code, code
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		slog.Warn("secrets-keeper: writing a response", "error", err)
	}
}
