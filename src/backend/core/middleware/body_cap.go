// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package middleware

import (
	"context"
	"io"
	"mime"
	"net/http"
	"sync/atomic"
)

// bodyCap is the per-request switch MaxBodySize installs and LiftBodyCap turns off.
type bodyCap struct{ lifted atomic.Bool }

type bodyCapKey struct{}

// cappedBody reads through the size cap until a route lifts it, then straight from the client.
type cappedBody struct {
	orig   io.ReadCloser
	capped io.ReadCloser
	cap    *bodyCap
}

func (b *cappedBody) Read(p []byte) (int, error) {
	if b.cap.lifted.Load() {
		return b.orig.Read(p)
	}
	return b.capped.Read(p)
}

func (b *cappedBody) Close() error { return b.orig.Close() }

// MaxBodySize caps every request body at maxBytes whatever its Content-Type, because a JSON
// handler decodes a text/plain or untyped body just the same. Upload routes opt out with
// LiftBodyCap, which only works because the cap is read lazily, after routing.
func MaxBodySize(maxBytes int64) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Body == nil || r.Body == http.NoBody {
				next.ServeHTTP(w, r)
				return
			}
			c := &bodyCap{}
			r = r.WithContext(context.WithValue(r.Context(), bodyCapKey{}, c))
			r.Body = &cappedBody{orig: r.Body, capped: http.MaxBytesReader(w, r.Body, maxBytes), cap: c}
			next.ServeHTTP(w, r)
		})
	}
}

// LiftBodyCap removes MaxBodySize's cap for a route that streams an upload and bounds its own size.
func LiftBodyCap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c, ok := r.Context().Value(bodyCapKey{}).(*bodyCap); ok {
			c.lifted.Store(true)
		}
		next.ServeHTTP(w, r)
	})
}

// LiftBodyCapForUploads lifts the cap only for a multipart or octet-stream body, the two shapes
// an upload is sent in; it fronts routes the host does not know individually, such as plugin
// routes, so their JSON endpoints stay capped while their uploads still stream.
func LiftBodyCapForUploads(next http.Handler) http.Handler {
	lifted := LiftBodyCap(next)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isUploadContentType(r.Header.Get("Content-Type")) {
			lifted.ServeHTTP(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// isUploadContentType reports whether contentType is multipart/form-data or application/octet-stream.
func isUploadContentType(contentType string) bool {
	media, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return false
	}
	return media == "multipart/form-data" || media == "application/octet-stream"
}
