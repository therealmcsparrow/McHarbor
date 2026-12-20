// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/incident"
)

// envelope is the host's wire shape, which the mcharbor CLI reads.
type envelope struct {
	Success bool   `json:"success"`
	Data    any    `json:"data,omitempty"`
	Error   string `json:"error,omitempty"`
	Code    string `json:"code,omitempty"`
	Detail  string `json:"detail,omitempty"`
}

func writeEnvelope(w http.ResponseWriter, status int, body envelope) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		return
	}
}

func respondOK(w http.ResponseWriter, data any) {
	writeEnvelope(w, http.StatusOK, envelope{Success: true, Data: data})
}

// refuse answers with a translated code and no cause.
func refuse(w http.ResponseWriter, r *http.Request, status int, code msgCode) {
	writeEnvelope(w, status, envelope{Error: translate(r, code), Code: string(code)})
}

// fail maps err onto a status and code. Only a vendor message marked ErrOperatorMessage, which
// the client builds without credentials, travels as detail; anything else stays in the log.
func fail(w http.ResponseWriter, r *http.Request, err error) {
	status, code := errorStatus(err)
	body := envelope{Error: translate(r, code), Code: string(code)}
	if code == codeProviderRefused {
		body.Detail = operatorDetail(err)
	}
	writeEnvelope(w, status, body)
}

// operatorDetail is the operator text of err without the sentinel's own prefix.
func operatorDetail(err error) string {
	return strings.TrimPrefix(err.Error(), incident.ErrOperatorMessage.Error()+": ")
}

func errorStatus(err error) (int, msgCode) {
	cases := []struct {
		target error
		status int
		code   msgCode
	}{
		{errHostTooOld, http.StatusNotImplemented, codeHostTooOld},
		{errChannelDenied, http.StatusForbidden, codeChannelDenied},
		{errChannelNotFound, http.StatusNotFound, codeChannelNotFound},
		{errChannelUnavailable, http.StatusServiceUnavailable, codeChannelUnavailable},
		{errEventMode, http.StatusBadRequest, codeEventMode},
		{incident.ErrOperatorMessage, http.StatusBadGateway, codeProviderRefused},
	}
	for _, c := range cases {
		if errors.Is(err, c.target) {
			return c.status, c.code
		}
	}
	return http.StatusBadGateway, codeProviderFailed
}
