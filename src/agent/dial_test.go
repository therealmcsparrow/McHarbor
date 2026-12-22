// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gorilla/websocket"
)

// TestTokenStaysOutOfTheURL guards the handshake against servers of both ages: one that reads the header
// never sees the token in a URL, not even when it refuses it; only an older one gets ?token=.
func TestTokenStaysOutOfTheURL(t *testing.T) {
	const token = "agt_secret"
	cases := map[string]struct {
		readsHeader, accepts bool
		wantURLs             []string
		wantErr              bool
	}{
		"current server":                    {readsHeader: true, accepts: true, wantURLs: []string{""}},
		"current server refuses the token":  {readsHeader: true, wantURLs: []string{""}, wantErr: true},
		"older server reads the URL":        {accepts: true, wantURLs: []string{"", "token=" + token}},
		"older server refuses, tried twice": {wantURLs: []string{"", "token=" + token}, wantErr: true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			var urls []string
			up := websocket.Upgrader{}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				urls = append(urls, r.URL.RawQuery)
				got := r.URL.Query().Get("token")
				if tc.readsHeader {
					w.Header().Set(agentAuthHeader, "header")
					got = strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
				}
				if got != token || !tc.accepts {
					w.WriteHeader(http.StatusUnauthorized)
					return
				}
				conn, err := up.Upgrade(w, r, nil)
				if err != nil {
					t.Error(err)
					return
				}
				if err := conn.Close(); err != nil {
					t.Error(err)
				}
			}))
			defer srv.Close()
			a := &Agent{logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
			a.cfg.AgentToken, a.cfg.McHarborURL = token, srv.URL
			wsURL, err := a.buildWSURL()
			if err != nil {
				t.Fatal(err)
			}
			conn, err := a.dialServer(context.Background(), websocket.DefaultDialer, wsURL)
			if (err != nil) != tc.wantErr {
				t.Fatalf("dialServer error = %v", err)
			}
			if conn != nil {
				if err := conn.Close(); err != nil {
					t.Error(err)
				}
			}
			if strings.Join(urls, "|") != strings.Join(tc.wantURLs, "|") {
				t.Fatalf("queries seen = %q, want %q", urls, tc.wantURLs)
			}
		})
	}
}
