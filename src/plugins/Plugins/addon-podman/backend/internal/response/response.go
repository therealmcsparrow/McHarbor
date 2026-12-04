// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package response writes the Podman plugin's envelope in the host's wire shape,
// so the frontend's assertSuccess and the CLI read it like any host route.
package response

import (
	"encoding/json"
	"net/http"

	"github.com/therealmcsparrow/mcharbor-addons/plugins/addon-podman/backend/internal/i18n"
	"github.com/therealmcsparrow/mcharbor/core/requestid"
	hostresponse "github.com/therealmcsparrow/mcharbor/core/response"
)

// Envelope matches the host's { success, data?, error?, code?, detail?, requestId? }.
type Envelope struct {
	Success   bool   `json:"success"`
	Data      any    `json:"data,omitempty"`
	Error     string `json:"error,omitempty"`
	Code      string `json:"code,omitempty"`
	Detail    string `json:"detail,omitempty"`
	RequestID string `json:"requestId,omitempty"`
}

func write(w http.ResponseWriter, status int, v Envelope) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		// The status line is already sent, so an encode failure has no one left to tell.
		return
	}
}

// OK sends a 200 success envelope.
func OK(w http.ResponseWriter, data any) {
	write(w, http.StatusOK, Envelope{Success: true, Data: data})
}

// Err sends a failure envelope with no cause; used for validation and 401/403.
func Err(w http.ResponseWriter, r *http.Request, status int, code i18n.MsgCode) {
	write(w, status, Envelope{
		Error: i18n.T(i18n.FromRequest(r), code), Code: string(code), RequestID: requestid.From(r.Context()),
	})
}

// Refuse is Err with the refused input named after the message and carried in data, the
// shape the host's own host_self.manage refusal uses; it never carries a cause.
func Refuse(w http.ResponseWriter, r *http.Request, status int, code i18n.MsgCode, named string, data any) {
	msg := i18n.T(i18n.FromRequest(r), code)
	if named != "" {
		msg += " (" + named + ")"
	}
	write(w, status, Envelope{Error: msg, Code: string(code), Data: data, RequestID: requestid.From(r.Context())})
}

// ErrCause is Err plus the host-redacted cause of err, shown to signed-in callers only.
func ErrCause(w http.ResponseWriter, r *http.Request, status int, code i18n.MsgCode, err error) {
	msg := i18n.T(i18n.FromRequest(r), code)
	write(w, status, Envelope{
		Error: msg, Code: string(code), Detail: hostresponse.DetailFor(r, err, msg),
		RequestID: requestid.From(r.Context()),
	})
}
