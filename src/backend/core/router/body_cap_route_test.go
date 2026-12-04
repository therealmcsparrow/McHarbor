// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package router

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/apispec"
	"github.com/therealmcsparrow/mcharbor/core/middleware"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

// TestBodyCapCoversEveryContentTypeButLiftedUploads drives the real /api chain: an untyped or
// text/plain body above the cap is cut off like JSON, while a route mounted with
// middleware.LiftBodyCap, the way the upload routes are, still receives its whole multipart body.
func TestBodyCapCoversEveryContentTypeButLiftedUploads(t *testing.T) {
	app := minimalAppDeps(t)
	read := func(w http.ResponseWriter, r *http.Request) {
		if _, err := io.Copy(io.Discard, r.Body); err != nil {
			w.WriteHeader(http.StatusRequestEntityTooLarge)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
	app.RegisterPublicRoutes(func(r *apispec.Router) {
		r.Post("/capped", read)
		r.With(middleware.LiftBodyCap).Post("/upload", func(w http.ResponseWriter, r *http.Request) {
			file, _, err := r.FormFile("file")
			if err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			defer func() { closeutil.Report(file.Close(), "upload part") }()
			n, err := io.Copy(io.Discard, file)
			if err != nil || n != 9<<20 {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			w.WriteHeader(http.StatusCreated)
		})
	})
	r := New(app)
	big := strings.Repeat(" ", 9<<20)

	for _, ct := range []string{"", "text/plain", "application/json", "application/x-www-form-urlencoded"} {
		req := httptest.NewRequest(http.MethodPost, "/api/capped", strings.NewReader(big))
		if ct != "" {
			req.Header.Set("Content-Type", ct)
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusRequestEntityTooLarge {
			t.Errorf("a 9 MiB %q body reached the handler whole: %d", ct, rec.Code)
		}
	}

	var form bytes.Buffer
	mw := multipart.NewWriter(&form)
	part, err := mw.CreateFormFile("file", "image.tar")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte(big)); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/upload", &form)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("a 9 MiB upload on a lifted route = %d, want 201", rec.Code)
	}
}
