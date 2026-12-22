// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package auth

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	coreauth "github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/contracts/signin"
)

func passkeyFixture(t *testing.T, maxPerIP int) (signin.PasskeyHost, *coreauth.Service, *sql.DB) {
	t.Helper()
	ext, _, database := newExternalLoginFixture(t, true, maxPerIP) // the account has a one-time code as well
	return newPasskeyHost(ext.h.app, nil), ext.h.app.AuthService, database
}

func passkeyCookie(rec *httptest.ResponseRecorder) string {
	for _, c := range rec.Result().Cookies() {
		if c.Name == coreauth.SessionCookie {
			return c.Value
		}
	}
	return ""
}

func TestPasskeySignInIsAStrongSessionWithoutACode(t *testing.T) {
	host, svc, database := passkeyFixture(t, 100)
	rec := httptest.NewRecorder()
	host.Complete(rec, externalRequest(), ldapUserID)
	session := passkeyCookie(rec)
	body := decodeBody(t, rec)
	if rec.Code != http.StatusOK || session == "" || body["mfaRequired"] != nil || body["user"] == nil {
		t.Fatalf("Complete = %d, cookie %v, %v", rec.Code, session != "", body)
	}
	if strong, err := svc.StrongSession(t.Context(), session); err != nil || !strong {
		t.Fatalf("StrongSession = %v, %v", strong, err)
	}
	password, err := svc.CreateSessionContext(t.Context(), ldapUserID)
	if err != nil {
		t.Fatal(err)
	}
	if strong, err := svc.StrongSession(t.Context(), password); err != nil || strong {
		t.Fatalf("another session of the same account = %v, %v; strength must not leak to it", strong, err)
	}
	var audited int
	if err := database.QueryRow(`SELECT COUNT(*) FROM audit_logs WHERE action = 'login' AND details LIKE '%passkey%'`).Scan(&audited); err != nil || audited != 1 {
		t.Fatalf("audit rows = %d, %v", audited, err)
	}
}

func TestPasskeySignInKeepsTheAccountGates(t *testing.T) {
	for name, tc := range map[string]struct {
		change string
		status int
	}{
		"disabled":          {`UPDATE users SET is_active = 0`, http.StatusForbidden},
		"locked":            {`UPDATE users SET password_locked_until = '2999-01-01T00:00:00Z', password_failed_count = 99`, http.StatusLocked},
		"service principal": {`UPDATE users SET principal_kind = 'service'`, http.StatusUnauthorized},
	} {
		t.Run(name, func(t *testing.T) {
			host, _, database := passkeyFixture(t, 100)
			if _, err := database.Exec(tc.change); err != nil {
				t.Fatal(err)
			}
			rec := httptest.NewRecorder()
			host.Complete(rec, externalRequest(), ldapUserID)
			if rec.Code != tc.status || passkeyCookie(rec) != "" {
				t.Fatalf("Complete = %d, cookie %v; want %d and none", rec.Code, passkeyCookie(rec) != "", tc.status)
			}
		})
	}
}

func TestRefusedPasskeysLockTheAddress(t *testing.T) {
	host, _, _ := passkeyFixture(t, 3)
	for range 3 {
		if !host.AddressAllowed(httptest.NewRecorder(), externalRequest()) {
			t.Fatal("locked out too early")
		}
		rec := httptest.NewRecorder()
		host.Refuse(rec, externalRequest(), "unknown")
		if rec.Code == http.StatusOK {
			t.Fatal("a refusal answered 200")
		}
	}
	rec := httptest.NewRecorder()
	if host.AddressAllowed(rec, externalRequest()) || rec.Code != http.StatusLocked {
		t.Fatalf("after three refusals: %d, want 423", rec.Code)
	}
}

// TestStepUpProofIsBoundAndSpentOnce: the proof of a passkey check opens one step-up window, for the user
// and session it was made for.
func TestStepUpProofIsBoundAndSpentOnce(t *testing.T) {
	_, svc, database := passkeyFixture(t, 100)
	ctx := t.Context()
	mine, err := svc.CreateSessionContext(ctx, ldapUserID)
	if err != nil {
		t.Fatal(err)
	}
	other, err := svc.CreateSessionContext(ctx, ldapUserID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.MintStepUpProof(ctx, "somebody-else", mine); err == nil {
		t.Fatal("a proof was made for a session of another user")
	}
	mint := func() string {
		proof, err := svc.MintStepUpProof(ctx, ldapUserID, mine)
		if err != nil {
			t.Fatal(err)
		}
		return proof
	}
	open := func(session, proof string) bool {
		_, err := svc.MintSudoWindow(ctx, ldapUserID, session, signin.SudoScopePasskeys, "", proof, nil)
		return err == nil
	}
	proof := mint()
	if open(other, proof) {
		t.Fatal("a proof opened a window on another session")
	}
	if !open(mine, proof) || open(mine, proof) {
		t.Fatal("a proof must open exactly one window")
	}
	expired := mint()
	if _, err := database.Exec(`UPDATE step_up_proofs SET expires_at = ?`, time.Now().Add(-time.Second).UTC().Format(time.RFC3339)); err != nil {
		t.Fatal(err)
	}
	if open(mine, expired) || open(mine, coreauth.StepUpProofPrefix+"guess") {
		t.Fatal("an expired or invented proof opened a window")
	}
	if ok, err := svc.HasSudoWindow(context.WithoutCancel(ctx), mine, signin.SudoScopePasskeys); err != nil || !ok {
		t.Fatalf("HasSudoWindow = %v, %v", ok, err)
	}
}
