// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/incident"
)

type fakeSMAX struct {
	mu        sync.Mutex
	logins    int
	posts     []map[string]any
	token     string
	expireOne bool
	listBody  string
	getBody   string
	postBody  string
	getStatus int
	listURLs  []string
}

func newFakeSMAX(t *testing.T) (*fakeSMAX, *httptest.Server, map[string]string) {
	t.Helper()
	f := &fakeSMAX{token: "tok-1", postBody: `{"entities":[{"entity":{"entity_type":"Incident","properties":{"Id":"10034"}},"completion_status":"OK","errorDetails":{}}],"meta":{"completion_status":"OK"}}`}
	mux := http.NewServeMux()
	mux.HandleFunc("/auth/authentication-endpoint/authenticate/token", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if r.URL.Query().Get("TENANTID") != "100000002" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		var creds map[string]string
		if err := json.NewDecoder(r.Body).Decode(&creds); err != nil || creds["password"] != "pw" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		f.logins++
		if f.logins > 1 {
			f.token = "tok-2"
		}
		write(t, w, f.token)
	})
	ces := func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		c, err := r.Cookie("SMAX_AUTH_TOKEN")
		if err != nil || c.Value != f.token || f.expireOne {
			f.expireOne = false
			w.Header().Set("Content-Type", "text/html")
			write(t, w, "<html>login</html>")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost:
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			f.posts = append(f.posts, body)
			write(t, w, f.postBody)
		case strings.HasSuffix(r.URL.Path, "/ces"):
			f.listURLs = append(f.listURLs, r.URL.RawQuery)
			write(t, w, orDefault(f.listBody, `{"entities":[],"meta":{"completion_status":"OK","total_count":0}}`))
		default:
			if f.getStatus != 0 {
				w.WriteHeader(f.getStatus)
			}
			write(t, w, f.getBody)
		}
	}
	mux.HandleFunc("/rest/100000002/ces", ces)
	mux.HandleFunc("/rest/100000002/ces/", ces)
	srv := httptest.NewTLSServer(mux)
	t.Cleanup(srv.Close)
	cfg := map[string]string{
		"instance_url": srv.URL, "tenant_id": "100000002", "username": "mch", "password": "pw",
		"external_system": "McHarbor", "service_id": "11639", "completion_code": "NoFaultFound",
	}
	return f, srv, cfg
}

func write(t *testing.T, w io.Writer, body string) {
	t.Helper()
	if _, err := io.WriteString(w, body); err != nil {
		t.Error(err)
	}
}

func orDefault(v, d string) string {
	if v == "" {
		return d
	}
	return v
}

func testClient(srv *httptest.Server) *Client { return NewClient(srv.Client()) }

func isOperator(err error) bool { return errors.Is(err, incident.ErrOperatorMessage) }

func containsSecret(s, secret string) bool { return strings.Contains(s, secret) }

func noRedirect(*http.Request, []*http.Request) error { return errRedirect }

func zeroTime() time.Time { return time.Time{} }
