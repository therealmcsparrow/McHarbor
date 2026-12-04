// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package response writes the ingress plugin's API envelope in the host's wire shape.
package response

import (
	"encoding/json"
	"net/http"

	"github.com/therealmcsparrow/mcharbor-addons/plugins/addon-ingress/backend/internal/i18n"
	"github.com/therealmcsparrow/mcharbor/core/requestid"
	hostresponse "github.com/therealmcsparrow/mcharbor/core/response"
)

// APIResponse matches the frontend contract.
type APIResponse struct {
	Success   bool   `json:"success"`
	Data      any    `json:"data,omitempty"`
	Error     string `json:"error,omitempty"`
	Code      string `json:"code,omitempty"`
	Detail    string `json:"detail,omitempty"`
	RequestID string `json:"requestId,omitempty"`
}

func write(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		return
	}
}

// OK sends a 200 success envelope.
func OK(w http.ResponseWriter, data any) {
	write(w, http.StatusOK, APIResponse{Success: true, Data: data})
}

// Created sends a 201 success envelope.
func Created(w http.ResponseWriter, data any) {
	write(w, http.StatusCreated, APIResponse{Success: true, Data: data})
}

// Err sends a failure envelope with a translated message for code.
func Err(w http.ResponseWriter, r *http.Request, status int, code i18n.MsgCode) {
	write(w, status, APIResponse{
		Error: i18n.T(i18n.FromRequest(r), code), Code: string(code), RequestID: requestid.From(r.Context()),
	})
}

// ErrCause is Err plus the redacted cause of err as detail, on authenticated requests.
func ErrCause(w http.ResponseWriter, r *http.Request, status int, code i18n.MsgCode, err error) {
	msg := i18n.T(i18n.FromRequest(r), code)
	write(w, status, APIResponse{
		Error: msg, Code: string(code), Detail: hostresponse.DetailFor(r, err, msg),
		RequestID: requestid.From(r.Context()),
	})
}

// EnvID reads the ?env= query parameter.
func EnvID(r *http.Request) string { return r.URL.Query().Get("env") }

// Decode parses a JSON body into target.
func Decode(r *http.Request, target any) error {
	defer func() { _ = r.Body.Close() }()
	return json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20)).Decode(target)
}
