// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/therealmcsparrow/mcharbor/core/requestid"
	hostresponse "github.com/therealmcsparrow/mcharbor/core/response"
)

// envelope is the host's wire shape, which the host's in-process caller also reads.
type envelope struct {
	Success   bool   `json:"success"`
	Data      any    `json:"data,omitempty"`
	Error     string `json:"error,omitempty"`
	Code      string `json:"code,omitempty"`
	Detail    string `json:"detail,omitempty"`
	RequestID string `json:"requestId,omitempty"`
}

func writeEnvelope(w http.ResponseWriter, status int, body envelope) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		return
	}
}

func ok(w http.ResponseWriter, data any) {
	writeEnvelope(w, http.StatusOK, envelope{Success: true, Data: data})
}

// refuse answers with a code and no cause, for refusals the caller caused (401, 403, 404).
func refuse(w http.ResponseWriter, r *http.Request, status int, code msgCode) {
	writeEnvelope(w, status, envelope{Error: translate(r, code), Code: string(code), RequestID: requestid.From(r.Context())})
}

// failCause answers with a code plus the host-redacted cause of err.
func failCause(w http.ResponseWriter, r *http.Request, status int, code msgCode, err error) {
	msg := translate(r, code)
	writeEnvelope(w, status, envelope{
		Error: msg, Code: string(code), Detail: hostresponse.DetailFor(r, err, msg), RequestID: requestid.From(r.Context()),
	})
}

// decode reads a JSON body of at most 64 KiB, refusing unknown fields.
func decode(w http.ResponseWriter, r *http.Request, into any) error {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	dec.DisallowUnknownFields()
	return dec.Decode(into)
}

// errorStatus maps a service error onto a status and code. Permission refusals carry no cause.
func errorStatus(err error) (int, msgCode, bool) {
	cases := []struct {
		target error
		status int
		code   msgCode
		cause  bool
	}{
		{ErrContainersPerm, http.StatusForbidden, codeContainersPerm, false},
		{ErrRevealPerm, http.StatusForbidden, codeRevealPerm, false},
		{ErrEnvMismatch, http.StatusBadRequest, codeEnvMismatch, false},
		{ErrNoStore, http.StatusNotFound, codeNoStore, false},
		{ErrNoShipper, http.StatusNotFound, codeNoShipper, false},
		{ErrStoreExists, http.StatusConflict, codeStoreExists, false},
		{ErrStoreEnv, http.StatusConflict, codeStoreEnv, false},
		{ErrShippersExist, http.StatusConflict, codeShippersExist, false},
		{ErrNotKubernetes, http.StatusConflict, codeNotKubernetes, false},
		{ErrRetentionRO, http.StatusConflict, codeRetentionRO, false},
		{ErrSharedAck, http.StatusConflict, codeSharedAck, false},
		{ErrRetentionBounds, http.StatusBadRequest, codeRetentionBounds, true},
		{ErrDestination, http.StatusBadRequest, codeDestination, true},
		{ErrInvalidInput, http.StatusBadRequest, codeInvalidInput, true},
		{ErrVault, http.StatusBadRequest, codeVault, true},
		{ErrUpstream, http.StatusBadGateway, codeUpstream, true},
		{ErrDocker, http.StatusBadGateway, codeDocker, true},
		{ErrSealing, http.StatusInternalServerError, codeSealing, true},
	}
	for _, c := range cases {
		if errors.Is(err, c.target) {
			return c.status, c.code, c.cause
		}
	}
	return http.StatusInternalServerError, codeFailed, true
}
