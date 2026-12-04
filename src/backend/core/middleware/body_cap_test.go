// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package middleware

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestMaxBodySize: the cap applies whatever the Content-Type says, LiftBodyCap removes it, and
// LiftBodyCapForUploads removes it only for a multipart or octet-stream body.
func TestMaxBodySize(t *testing.T) {
	tests := []struct {
		name        string
		method      string
		contentType string
		lift        func(http.Handler) http.Handler
		wantLimited bool
	}{
		{name: "post json", method: http.MethodPost, contentType: "application/json", wantLimited: true},
		{name: "patch json suffix", method: http.MethodPatch, contentType: "application/vnd.api+json", wantLimited: true},
		{name: "post missing content type", method: http.MethodPost, wantLimited: true},
		{name: "post text", method: http.MethodPost, contentType: "text/plain", wantLimited: true},
		{name: "put octet stream", method: http.MethodPut, contentType: "application/octet-stream", wantLimited: true},
		{name: "delete with a body", method: http.MethodDelete, contentType: "application/json", wantLimited: true},
		{name: "lifted route", method: http.MethodPost, contentType: "text/plain", lift: LiftBodyCap, wantLimited: false},
		{name: "upload lift, multipart", method: http.MethodPost, contentType: "multipart/form-data; boundary=x", lift: LiftBodyCapForUploads, wantLimited: false},
		{name: "upload lift, octet stream", method: http.MethodPut, contentType: "application/octet-stream", lift: LiftBodyCapForUploads, wantLimited: false},
		{name: "upload lift, json stays capped", method: http.MethodPost, contentType: "application/json", lift: LiftBodyCapForUploads, wantLimited: true},
		{name: "upload lift, untyped stays capped", method: http.MethodPost, lift: LiftBodyCapForUploads, wantLimited: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var readErr error
			var h http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, readErr = io.ReadAll(r.Body)
				w.WriteHeader(http.StatusNoContent)
			})
			if tt.lift != nil {
				h = tt.lift(h)
			}
			req := httptest.NewRequest(tt.method, "/", strings.NewReader("abc"))
			if tt.contentType != "" {
				req.Header.Set("Content-Type", tt.contentType)
			}
			MaxBodySize(2)(h).ServeHTTP(httptest.NewRecorder(), req)

			if tt.wantLimited && readErr == nil {
				t.Fatal("expected limited body read error")
			}
			if !tt.wantLimited && readErr != nil {
				t.Fatalf("unexpected body read error: %v", readErr)
			}
		})
	}
}
