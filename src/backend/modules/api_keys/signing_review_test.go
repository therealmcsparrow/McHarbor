// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package apikeys

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// reviewRouter mounts update and rotate behind a chi router so {id} resolves, with the
// fixture's encryption service, as production wires them. window says whether the session
// holds a live api_keys.edit step-up window; it starts open.
func reviewRouter(t *testing.T, f *signedFixture) (http.Handler, *bool) {
	t.Helper()
	for _, stmt := range []string{
		`INSERT INTO roles (id, name, permissions) VALUES ('r-admin', 'r-admin', '["*"]')`,
		`INSERT INTO user_roles (id, user_id, role_id, environment_id) VALUES ('ur-admin', 'user-1', 'r-admin', NULL)`,
	} {
		if _, err := f.db.Exec(stmt); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	h := NewHandler(&router.AppDeps{
		DB:          f.db,
		RBACService: f.svc.rbac,
		AuditLog:    audit.NewLogger(f.db, "test-secret"),
		Logger:      slog.New(slog.NewTextHandler(io.Discard, nil)),
		Encryption:  f.svc.enc,
	})
	window := true
	h.stepUp = func(*http.Request) bool { return window }
	r := chi.NewRouter()
	r.Patch("/api/api-keys/{id}", h.HandleUpdate)
	r.Post("/api/api-keys/{id}/rotate", h.HandleRotate)
	return r, &window
}

// asCaller serves method/path with body as user-1, through the key principal when one is given.
func asCaller(h http.Handler, method, path, body string, principal *rbac.APIKeyPrincipal) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	ctx := context.WithValue(req.Context(), auth.UserContextKey, &auth.User{ID: "user-1", Username: "carlo"})
	if principal != nil {
		ctx = rbac.WithAPIKey(ctx, principal)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req.WithContext(ctx))
	return rec
}

// TestEditNeedsStepUpOrASignedKey guards the CEO rule: a session edits a key only inside a
// live api_keys.edit step-up window; an API key (which cannot step up) edits only when it signs
// its own requests, and never the signing flag; a session switching signing off is audited as
// a warning; an unsigned key cannot rotate a signed key.
func TestEditNeedsStepUpOrASignedKey(t *testing.T) {
	f := newSignedFixture(t)
	h, window := reviewRouter(t, f)
	plainCaller := &rbac.APIKeyPrincipal{KeyID: f.plain.ID, Scopes: []rbac.Permission{"*"}}
	signedCaller := &rbac.APIKeyPrincipal{KeyID: f.signed.ID, Scopes: []rbac.Permission{"*"}}
	target := mustCreate(t, f.svc, &CreateAPIKeyInput{Name: "target", Scopes: []string{"stacks.view"}})
	path := "/api/api-keys/" + target.ID

	*window = false
	if rec := asCaller(h, http.MethodPatch, path, `{"name":"x"}`, nil); rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), string(i18n.ErrSudoRequired)) {
		t.Errorf("session without a step-up window: %d %s, want 403 %s", rec.Code, rec.Body.String(), i18n.ErrSudoRequired)
	}
	*window = true
	if rec := asCaller(h, http.MethodPatch, path, `{"name":"x"}`, nil); rec.Code != http.StatusOK {
		t.Errorf("session inside a step-up window: %d %s, want 200", rec.Code, rec.Body.String())
	}

	for name, c := range map[string]struct {
		body   string
		caller *rbac.APIKeyPrincipal
		code   string
	}{
		"unsigned key renaming":         {`{"name":"y"}`, plainCaller, string(ErrAPIKeySigningNeedsSignedCaller)},
		"unsigned key enabling signing": {`{"requireSignedRequests":true}`, plainCaller, string(ErrAPIKeySigningNeedsSession)},
		"signed key enabling signing":   {`{"requireSignedRequests":true}`, signedCaller, string(ErrAPIKeySigningNeedsSession)},
	} {
		if rec := asCaller(h, http.MethodPatch, path, c.body, c.caller); rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), c.code) {
			t.Errorf("%s: %d %s, want 403 %s", name, rec.Code, rec.Body.String(), c.code)
		}
	}
	if rec := asCaller(h, http.MethodPatch, "/api/api-keys/"+f.signed.ID, `{"requireSignedRequests":false}`, signedCaller); rec.Code != http.StatusForbidden ||
		!strings.Contains(rec.Body.String(), string(ErrAPIKeySigningNeedsSession)) {
		t.Errorf("signed key disabling signing: %d %s, want 403 %s", rec.Code, rec.Body.String(), ErrAPIKeySigningNeedsSession)
	}
	if rec := asCaller(h, http.MethodPatch, path, `{"name":"by-a-signed-key"}`, signedCaller); rec.Code != http.StatusOK {
		t.Errorf("signed key renaming: %d %s, want 200", rec.Code, rec.Body.String())
	}
	if rec := asCaller(h, http.MethodPost, "/api/api-keys/"+f.signed.ID+"/rotate", ``, plainCaller); rec.Code != http.StatusForbidden {
		t.Errorf("unsigned key rotating a signed key: %d %s, want 403", rec.Code, rec.Body.String())
	}

	if rec := asCaller(h, http.MethodPatch, path, `{"requireSignedRequests":true}`, nil); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), `"signingSecret":"mchs_`) {
		t.Errorf("session enabling signing: %d %s, want 200 with the secret", rec.Code, rec.Body.String())
	}
	if rec := asCaller(h, http.MethodPatch, "/api/api-keys/"+f.signed.ID, `{"requireSignedRequests":false}`, nil); rec.Code != http.StatusOK {
		t.Fatalf("session disabling signing: %d %s, want 200", rec.Code, rec.Body.String())
	}
	var severity, details string
	if err := f.db.QueryRow(`SELECT severity, COALESCE(details, '') FROM audit_logs WHERE action = 'update' AND entity_id = ? AND details <> ''`, f.signed.ID).Scan(&severity, &details); err != nil {
		t.Fatal(err)
	}
	if severity != "warning" || details != "require_signed=false" {
		t.Errorf("disable audit = %s %q, want warning require_signed=false", severity, details)
	}
}

// TestKeyPrincipalCannotTouchAWiderKey guards the pre-existing gap: a signed key holding only
// stacks.view must not rename or rotate a key that can do more than it can.
func TestKeyPrincipalCannotTouchAWiderKey(t *testing.T) {
	f := newSignedFixture(t)
	h, _ := reviewRouter(t, f)
	narrow := &rbac.APIKeyPrincipal{KeyID: f.signed.ID, Scopes: []rbac.Permission{"stacks.view"}}
	wide := mustCreate(t, f.svc, &CreateAPIKeyInput{Name: "wide", RoleIDs: []string{"r-deploy"}})

	rec := asCaller(h, http.MethodPatch, "/api/api-keys/"+wide.ID, `{"name":"renamed"}`, narrow)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), string(i18n.ErrAPIKeyGrantExceedsCaller)) {
		t.Errorf("narrow key editing a wider key: %d %s, want 400 %s", rec.Code, rec.Body.String(), i18n.ErrAPIKeyGrantExceedsCaller)
	}
	rec = asCaller(h, http.MethodPost, "/api/api-keys/"+wide.ID+"/rotate", ``, narrow)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), string(i18n.ErrAPIKeyGrantExceedsCaller)) {
		t.Errorf("narrow key rotating a wider key: %d %s, want 400 %s", rec.Code, rec.Body.String(), i18n.ErrAPIKeyGrantExceedsCaller)
	}
	if !mustGet(t, f.svc, wide.ID).IsActive {
		t.Fatal("the wider key was rotated away")
	}
	same := mustCreate(t, f.svc, &CreateAPIKeyInput{Name: "same", Scopes: []string{"stacks.view"}})
	if rec := asCaller(h, http.MethodPatch, "/api/api-keys/"+same.ID, `{"name":"ok"}`, narrow); rec.Code != http.StatusOK {
		t.Errorf("narrow key editing an equal key: %d %s, want 200", rec.Code, rec.Body.String())
	}
}

// TestSignedRequestCannotBeReplayedWithAnotherKey guards M3: a request signed for the parent
// is refused when replayed under its exchanged child's Bearer key.
func TestSignedRequestCannotBeReplayedWithAnotherKey(t *testing.T) {
	f := newSignedFixture(t)
	child, err := f.svc.Exchange(context.Background(), f.signed.ID, &ExchangeAPIKeyInput{}, time.Now().UTC())
	if err != nil {
		t.Fatalf("Exchange: %v", err)
	}
	signed := signedRequest(t, http.MethodGet, "/api/stacks", f.signed.Key, f.signed.SigningSecret, nil, f.now, "nonce-crosskey-0001", nil)
	headers := signed.Header.Clone()
	if status, code := f.serve(signed); status != http.StatusNoContent {
		t.Fatalf("parent: %d %q", status, code)
	}
	replay := httptest.NewRequest(http.MethodGet, "/api/stacks", nil)
	replay.Header = headers
	replay.Header.Set("Authorization", "Bearer "+child.Key)
	if status, code := f.serve(replay); status != http.StatusUnauthorized {
		t.Fatalf("replay under the child key: %d %q, want 401", status, code)
	}
}

// TestCanonicalQueryKeepsValueOrder guards L3: pairs sort by key only, so a repeated key keeps
// the order its values were sent in, which a server reading the first value depends on.
func TestCanonicalQueryKeepsValueOrder(t *testing.T) {
	got, err := CanonicalQuery("tag=b&env=x&tag=a")
	if err != nil {
		t.Fatal(err)
	}
	if want := "env=x&tag=b&tag=a"; got != want {
		t.Fatalf("CanonicalQuery = %q, want %q", got, want)
	}
}

// TestNonceLedgerIsSharedWithTheParent guards M3's ledger key: an exchanged child cannot reuse
// a nonce its parent already spent, even signed correctly with its own secret.
func TestNonceLedgerIsSharedWithTheParent(t *testing.T) {
	f := newSignedFixture(t)
	child, err := f.svc.Exchange(context.Background(), f.signed.ID, &ExchangeAPIKeyInput{}, time.Now().UTC())
	if err != nil {
		t.Fatalf("Exchange: %v", err)
	}
	const nonce = "nonce-shared-000001"
	if status, code := f.serve(signedRequest(t, http.MethodGet, "/api/stacks", f.signed.Key, f.signed.SigningSecret, nil, f.now, nonce, nil)); status != http.StatusNoContent {
		t.Fatalf("parent: %d %q", status, code)
	}
	if status, code := f.serve(signedRequest(t, http.MethodGet, "/api/stacks", child.Key, child.SigningSecret, nil, f.now, nonce, nil)); code != string(ErrAPIKeySignatureReplayed) {
		t.Fatalf("child reusing the parent's nonce: %d %q, want %s", status, code, ErrAPIKeySignatureReplayed)
	}
}

// TestChildWithMissingParentFailsClosed guards L5: an exchanged key whose parent row is gone
// is refused, never treated as a key that does not require signing.
func TestChildWithMissingParentFailsClosed(t *testing.T) {
	f := newSignedFixture(t)
	plainChild, err := f.svc.Exchange(context.Background(), f.plain.ID, &ExchangeAPIKeyInput{}, time.Now().UTC())
	if err != nil {
		t.Fatalf("Exchange: %v", err)
	}
	if _, err := f.db.Exec(`UPDATE api_keys SET parent_id = 'gone' WHERE id = ?`, plainChild.ID); err != nil {
		t.Fatal(err)
	}
	if status, code := f.serve(signedRequest(t, http.MethodGet, "/api/stacks", plainChild.Key, "", nil, f.now, "", nil)); status != http.StatusUnauthorized {
		t.Fatalf("child of a missing parent: %d %q, want 401", status, code)
	}
}

// TestSigningToggleLosesARaceCleanly guards L4: a toggle whose read is stale (the flag already
// flipped) writes nothing and reports the conflict instead of replacing a live secret.
func TestSigningToggleLosesARaceCleanly(t *testing.T) {
	f := newSignedFixture(t)
	ctx := context.Background()
	tx, err := f.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	// The key is already signed; a second "turn on" decided on a stale read must lose.
	if err := writeSigningFlag(ctx, tx, f.signed.ID, true, "sealed-by-the-loser"); !errors.Is(err, ErrSigningStateChanged) {
		t.Fatalf("stale toggle = %v, want ErrSigningStateChanged", err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	var stored string
	if err := f.db.QueryRow(`SELECT signing_secret FROM api_keys WHERE id = ?`, f.signed.ID).Scan(&stored); err != nil || stored == "sealed-by-the-loser" {
		t.Fatalf("the losing toggle overwrote the secret: %q, %v", stored, err)
	}
}

// TestBodyIsNotReadBeforeTheSignatureVerifies guards L1: a request with a wrong signature is
// refused without the server reading a byte of its body.
func TestBodyIsNotReadBeforeTheSignatureVerifies(t *testing.T) {
	f := newSignedFixture(t)
	body := &countingReader{r: strings.NewReader(`{"pull":true}`)}
	req := signedRequest(t, http.MethodPost, "/api/stacks/web/deploy", f.signed.Key, f.signed.SigningSecret+"wrong", []byte(`{"pull":true}`), f.now, "nonce-noread-000001", nil)
	req.Body = io.NopCloser(body)
	if status, code := f.serve(req); code != string(ErrAPIKeySignatureInvalid) {
		t.Fatalf("bad signature: %d %q", status, code)
	}
	if body.n != 0 {
		t.Fatalf("the server read %d body bytes before checking the signature", body.n)
	}
}

// countingReader counts the bytes read through it.
type countingReader struct {
	r io.Reader
	n int
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += n
	return n, err
}
