// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package identity

import (
	"context"
	"database/sql"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/config"
	"github.com/therealmcsparrow/mcharbor/core/contracts/signin"
	plugin "github.com/therealmcsparrow/mcharbor/core/plugin/specs/identity"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

type recordedSignIn struct {
	s          signin.SignIn
	hasRequest bool
	remote     string
}

type signInSpy struct {
	got []recordedSignIn
}

func (s *signInSpy) RecordSignIn(_ context.Context, req signin.RequestInfo, in signin.SignIn) {
	r := recordedSignIn{s: in, hasRequest: req.Request != nil}
	if req.Request != nil {
		r.remote = req.Request.RemoteAddr
	}
	s.got = append(s.got, r)
}

// oidcCallbackClient answers the code exchange with one upstream subject.
type oidcCallbackClient struct {
	plugin.IdentityAdapterClient
}

func (oidcCallbackClient) HandleCallback(context.Context, map[string]string, plugin.IdentityCallbackRequest) (*plugin.IdentityCallbackResult, error) {
	return &plugin.IdentityCallbackResult{Subject: "sub-dana", Email: "dana@corp.test", DisplayName: "Dana"}, nil
}

// oidcCallbackFixture is an enabled, auto-provisioning OIDC provider behind a handler whose
// sign-in recorder is a spy.
type oidcCallbackFixture struct {
	h          *Handler
	spy        *signInSpy
	db         *sql.DB
	providerID string
}

func newOIDCCallbackFixture(t *testing.T) *oidcCallbackFixture {
	t.Helper()
	svc, database := openIdentityTestDB(t)
	svc.WithAuthorizer(allowAll{})
	svc.authSvc = auth.NewService(database)
	mustExec(t, database, "INSERT INTO users (id, username, password_hash) VALUES ('user1', 'user1', 'x')")
	svc.lookupAdapter = func(string) (plugin.IdentityAdapterClient, plugin.IdentityAdapterSpec, bool) {
		return oidcCallbackClient{}, plugin.IdentityAdapterSpec{ProviderType: "generic_oidc"}, true
	}
	autoProvision := true
	p, err := svc.Create(t.Context(), "user1", CreateProviderInput{
		Name: "corp", ProviderType: "generic_oidc", ClientID: "cid", ClientSecret: "secret", AutoProvision: &autoProvision,
	})
	if err != nil {
		t.Fatalf("creating provider: %v", err)
	}
	mustExec(t, database, "UPDATE identity_providers SET enabled = 1 WHERE id = ?", p.ID)
	spy := &signInSpy{}
	h := &Handler{
		app: &router.AppDeps{
			Config:   &config.Config{},
			DB:       database,
			AuditLog: audit.NewLogger(database, "test-secret"),
			Logger:   slog.New(slog.NewTextHandler(io.Discard, nil)),
		},
		service: svc,
		signIns: spy,
	}
	return &oidcCallbackFixture{h: h, spy: spy, db: database, providerID: p.ID}
}

// assertRefused checks a callback for state was turned away: back to the login page, no
// cookie, no session row and nothing reported to the sign-in history.
func (f *oidcCallbackFixture) assertRefused(t *testing.T, state, why string) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/identity-providers/callback?state="+state+"&code=abc", nil)
	rec := httptest.NewRecorder()
	f.h.HandleCallback(rec, req)
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != "/login?error=oidc_failed" {
		t.Fatalf("%s: callback = %d to %q; want the login page with oidc_failed", why, rec.Code, rec.Header().Get("Location"))
	}
	for _, c := range rec.Result().Cookies() {
		if c.Name == auth.SessionCookie && c.Value != "" {
			t.Fatalf("%s: a session cookie was set", why)
		}
	}
	var sessions int
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM sessions`).Scan(&sessions); err != nil {
		t.Fatal(err)
	}
	if sessions != 0 {
		t.Fatalf("%s: %d sessions minted; want none", why, sessions)
	}
	if len(f.spy.got) != 0 {
		t.Fatalf("%s: recorder calls = %d; a refused callback is not a sign-in", why, len(f.spy.got))
	}
}

func TestOIDCCallbackRefusesAnExpiredState(t *testing.T) {
	f := newOIDCCallbackFixture(t)
	past := time.Now().UTC().Add(-time.Minute).Format(time.RFC3339)
	mustExec(t, f.db, `INSERT INTO oidc_states (id, provider_id, state, nonce, redirect_url, expires_at, created_at)
		VALUES ('st-old', ?, 'state-old', '', '', ?, ?)`, f.providerID, past, past)
	f.assertRefused(t, "state-old", "expired state")
}

func TestOIDCCallbackRefusesAnUnreadableExpiry(t *testing.T) {
	f := newOIDCCallbackFixture(t)
	now := time.Now().UTC().Format(time.RFC3339)
	mustExec(t, f.db, `INSERT INTO oidc_states (id, provider_id, state, nonce, redirect_url, expires_at, created_at)
		VALUES ('st-bad', ?, 'state-bad', '', '', 'not-a-time', ?)`, f.providerID, now)
	f.assertRefused(t, "state-bad", "unreadable expiry")
}

func TestOIDCCallbackSignInIsReportedToTheRecorder(t *testing.T) {
	f := newOIDCCallbackFixture(t)
	if err := f.h.service.storeOIDCState(t.Context(), "state-1", f.providerID); err != nil {
		t.Fatal(err)
	}
	h, spy := f.h, f.spy
	req := httptest.NewRequest(http.MethodGet, "/api/identity-providers/callback?state=state-1&code=abc", nil)
	req.RemoteAddr = "198.51.100.20:5555"
	rec := httptest.NewRecorder()
	h.HandleCallback(rec, req)

	var cookie *http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == auth.SessionCookie {
			cookie = c
		}
	}
	if rec.Code != http.StatusFound || cookie == nil || rec.Header().Get("Location") != "/" {
		t.Fatalf("callback = %d to %q, cookie %v; want a signed-in redirect home", rec.Code, rec.Header().Get("Location"), cookie)
	}
	if len(spy.got) != 1 {
		t.Fatalf("recorder calls = %d; want 1 for the OIDC sign-in", len(spy.got))
	}
	got := spy.got[0]
	if got.s.SessionID != cookie.Value || got.s.UserID == "" || !got.hasRequest || got.remote != "198.51.100.20:5555" {
		t.Fatalf("recorded %+v; want the issued session, the provisioned user and the callback request", got)
	}
}

func TestPluginIssuedSessionIsReportedWithoutARequest(t *testing.T) {
	_, database := openIdentityTestDB(t)
	mustExec(t, database, "INSERT INTO users (id, username, password_hash) VALUES ('user1', 'user1', 'x')")
	spy := &signInSpy{}
	issuer := NewHostSessionIssuerWithRecorder(auth.NewService(database), spy)
	sessionID, _, err := issuer.IssueSession("user1")
	if err != nil {
		t.Fatal(err)
	}
	if len(spy.got) != 1 || spy.got[0].s.SessionID != sessionID || spy.got[0].s.UserID != "user1" || spy.got[0].hasRequest {
		t.Fatalf("recorded %+v; want the plugin's session, without a request", spy.got)
	}
}

// TestPluginIssuedSessionForRequestIsRecordedWithTheClient: a plugin that signs a user in on its
// own callback hands the host that request, and the recorder gets it, so the session is stamped
// with the client and the new-location check runs.
func TestPluginIssuedSessionForRequestIsRecordedWithTheClient(t *testing.T) {
	_, database := openIdentityTestDB(t)
	mustExec(t, database, "INSERT INTO users (id, username, password_hash) VALUES ('user1', 'user1', 'x')")
	spy := &signInSpy{}
	issuer := NewHostSessionIssuerWithRecorder(auth.NewService(database), spy)
	req := httptest.NewRequest(http.MethodGet, "/api/plugins/sso/callback", nil)
	req.RemoteAddr = "203.0.113.9:4444"
	sessionID, expires, err := issuer.IssueSessionForRequest(req, "user1")
	if err != nil {
		t.Fatal(err)
	}
	if expires != int(auth.SessionDuration.Seconds()) {
		t.Fatalf("expires = %d; want the host session lifetime", expires)
	}
	if len(spy.got) != 1 || spy.got[0].s.SessionID != sessionID || spy.got[0].s.UserID != "user1" ||
		!spy.got[0].hasRequest || spy.got[0].remote != "203.0.113.9:4444" {
		t.Fatalf("recorded %+v; want the plugin's session with its callback request", spy.got)
	}
}
