// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package auth

import (
	"context"
	"database/sql"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	coreauth "github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/config"
	"github.com/therealmcsparrow/mcharbor/core/contracts/signin"
	"github.com/therealmcsparrow/mcharbor/core/contracts/usernotice"
	coredb "github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/firstrun"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

const (
	signInUserID   = "signin-user"
	signInPassword = "correct horse battery staple"
	firefox132     = "Mozilla/5.0 (X11; Linux x86_64; rv:132.0) Gecko/20100101 Firefox/132.0"
	firefox133     = "Mozilla/5.0 (Windows NT 10.0; rv:133.0) Gecko/20100101 Firefox/133.0"
	chrome131      = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
)

type sentNotice struct {
	userID string
	notice usernotice.Notice
}

type noticeRecorder struct {
	mu   sync.Mutex
	sent []sentNotice
}

func (n *noticeRecorder) NotifyUser(_ context.Context, userID string, notice usernotice.Notice) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.sent = append(n.sent, sentNotice{userID: userID, notice: notice})
	return nil
}

func (n *noticeRecorder) count() int {
	n.mu.Lock()
	defer n.mu.Unlock()
	return len(n.sent)
}

func newSignInFixture(t *testing.T) (*Handler, *noticeRecorder, *sql.DB) {
	t.Helper()
	return newSignInFixtureSeeded(t, true)
}

// newSignInFixtureSeeded builds the fixture, with or without the existing account "sam".
func newSignInFixtureSeeded(t *testing.T, seedUser bool) (*Handler, *noticeRecorder, *sql.DB) {
	t.Helper()
	database, err := coredb.OpenSQLite(filepath.Join(t.TempDir(), "signin.db"))
	if err != nil {
		t.Fatalf("opening test database: %v", err)
	}
	t.Cleanup(func() {
		if err := database.Close(); err != nil {
			t.Errorf("closing test database: %v", err)
		}
	})
	if err := coredb.Migrate(database, coredb.DriverSQLite); err != nil {
		t.Fatalf("migrating: %v", err)
	}
	hash, err := coreauth.HashPassword(signInPassword)
	if err != nil {
		t.Fatalf("hashing: %v", err)
	}
	if seedUser {
		if _, err := database.Exec(`INSERT INTO users (id, username, password_hash, is_active) VALUES (?, 'sam', ?, 1)`, signInUserID, hash); err != nil {
			t.Fatalf("seeding user: %v", err)
		}
	}
	app := &router.AppDeps{
		Config:      &config.Config{},
		DB:          database,
		AuthService: coreauth.NewService(database),
		AuditLog:    audit.NewLogger(database, "test-secret"),
		Logger:      slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	notices := &noticeRecorder{}
	h := NewHandlerWithMFA(app, nil, nil)
	h.notices = notices
	return h, notices, database
}

func signIn(t *testing.T, h *Handler, ip, ua string) string {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"username":"sam","password":"`+signInPassword+`"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", ua)
	req.RemoteAddr = ip + ":40000"
	rec := httptest.NewRecorder()
	h.HandleLogin(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("login from %s = %d %s", ip, rec.Code, rec.Body.String())
	}
	cookie := sessionCookie(rec)
	if cookie == nil {
		t.Fatal("login set no session cookie")
	}
	return cookie.Value
}

func TestLoginStampsTheSessionWithAddressAndAgent(t *testing.T) {
	h, _, database := newSignInFixture(t)
	sessionID := signIn(t, h, "203.0.113.7", firefox133)
	var ip, ua string
	if err := database.QueryRow(`SELECT COALESCE(ip_address, ''), COALESCE(user_agent, '') FROM sessions WHERE id = ?`, coreauth.SessionKey(sessionID)).Scan(&ip, &ua); err != nil {
		t.Fatalf("reading session: %v", err)
	}
	if ip != "203.0.113.7" || ua != firefox133 {
		t.Fatalf("session ip/ua = %q / %q; want the signing-in client's", ip, ua)
	}
}

func TestLoginRecordsASuccessfulAttempt(t *testing.T) {
	h, _, database := newSignInFixture(t)
	signIn(t, h, "203.0.113.7", firefox133)
	n := queryInt(t, database, `SELECT COUNT(*) FROM login_attempts WHERE user_id = ? AND succeeded = 1 AND ip_address = ? AND user_agent = ? AND ip_source <> ''`,
		signInUserID, "203.0.113.7", firefox133)
	if n != 1 {
		t.Fatalf("successful attempts recorded = %d; want 1, or the history only ever shows failures", n)
	}
}

func TestFirstSignInRaisesNoNotice(t *testing.T) {
	h, notices, _ := newSignInFixture(t)
	signIn(t, h, "203.0.113.7", firefox133)
	if notices.count() != 0 {
		t.Fatalf("first sign-in raised %d notices; an account's first sign-in has no known location to differ from", notices.count())
	}
}

func TestSameAddressAndBrowserRaisesNoNotice(t *testing.T) {
	h, notices, _ := newSignInFixture(t)
	signIn(t, h, "203.0.113.7", firefox132)
	signIn(t, h, "203.0.113.7", firefox133)
	if notices.count() != 0 {
		t.Fatalf("a known address and browser raised %d notices; a browser update is not a new location", notices.count())
	}
}

func TestNewAddressRaisesOneNoticeForThatUser(t *testing.T) {
	h, notices, _ := newSignInFixture(t)
	signIn(t, h, "203.0.113.7", firefox133)
	signIn(t, h, "198.51.100.20", firefox133)
	if notices.count() != 1 {
		t.Fatalf("notices = %d; want 1 for the new address", notices.count())
	}
	got := notices.sent[0]
	if got.userID != signInUserID {
		t.Fatalf("notice went to %q; want the signing-in user only", got.userID)
	}
	if !strings.Contains(got.notice.Message, "198.51.100.20") || !strings.Contains(got.notice.Message, "Firefox") {
		t.Fatalf("notice message %q does not name the address and browser", got.notice.Message)
	}
	signIn(t, h, "198.51.100.20", firefox133)
	if notices.count() != 1 {
		t.Fatalf("notices = %d after a repeat from the now-known address; want still 1", notices.count())
	}
}

func TestNewBrowserOnAKnownAddressRaisesANotice(t *testing.T) {
	h, notices, _ := newSignInFixture(t)
	signIn(t, h, "203.0.113.7", firefox133)
	signIn(t, h, "203.0.113.7", chrome131)
	if notices.count() != 1 {
		t.Fatalf("notices = %d; want 1, the address matched but the browser family did not", notices.count())
	}
}

func TestASignInOlderThanTheWindowDoesNotCountAsKnown(t *testing.T) {
	h, notices, database := newSignInFixture(t)
	old := time.Now().UTC().Add(-100 * 24 * time.Hour).Format(time.RFC3339)
	if _, err := database.Exec(`INSERT INTO login_attempts (id, username, ip_address, ip_source, succeeded, user_id, user_agent, reason, created_at)
		VALUES ('old-1', 'sam', '203.0.113.7', 'peer', 1, ?, ?, '', ?)`, signInUserID, firefox133, old); err != nil {
		t.Fatalf("seeding old sign-in: %v", err)
	}
	if _, err := database.Exec(`INSERT INTO auth_sign_in_markers (id, user_id, created_at, updated_at) VALUES ('m1', ?, ?, ?)`, signInUserID, old, old); err != nil {
		t.Fatalf("seeding marker: %v", err)
	}
	signIn(t, h, "203.0.113.7", firefox133)
	if notices.count() != 1 {
		t.Fatalf("notices = %d; want 1, a match from 100 days ago is outside the 90-day window", notices.count())
	}
}

func TestFailedAttemptsDoNotMakeALocationKnown(t *testing.T) {
	h, notices, database := newSignInFixture(t)
	signIn(t, h, "203.0.113.7", firefox133)
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := database.Exec(`INSERT INTO login_attempts (id, username, ip_address, ip_source, succeeded, user_id, user_agent, reason, created_at)
		VALUES ('fail-1', 'sam', '198.51.100.20', 'peer', 0, ?, ?, 'invalid_credentials', ?)`, signInUserID, firefox133, now); err != nil {
		t.Fatalf("seeding failure: %v", err)
	}
	signIn(t, h, "198.51.100.20", firefox133)
	if notices.count() != 1 {
		t.Fatalf("notices = %d; want 1, a failed guess from an address must not vouch for it", notices.count())
	}
}

func TestASignInAfterTheHistoryWasPrunedIsNotAFirstSignIn(t *testing.T) {
	h, notices, database := newSignInFixture(t)
	signIn(t, h, "203.0.113.7", firefox133)
	if _, err := database.Exec(`DELETE FROM login_attempts`); err != nil {
		t.Fatalf("pruning: %v", err)
	}
	signIn(t, h, "203.0.113.7", firefox133)
	if notices.count() != 1 {
		t.Fatalf("notices = %d; want 1: the retention pruned every earlier row, so nothing vouches for the address, but the account has signed in before", notices.count())
	}
}

func TestMarkersAreSeededFromLastLogin(t *testing.T) {
	h, notices, database := newSignInFixture(t)
	if _, err := database.Exec(`UPDATE users SET last_login = '2026-01-01T00:00:00Z' WHERE id = ?`, signInUserID); err != nil {
		t.Fatal(err)
	}
	raw, err := migrationFiles.ReadFile("migrations/185_auth_sign_in_markers.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(string(raw)); err != nil {
		t.Fatalf("re-running the marker migration: %v", err)
	}
	if n := queryInt(t, database, `SELECT COUNT(*) FROM auth_sign_in_markers WHERE user_id = ?`, signInUserID); n != 1 {
		t.Fatalf("markers = %d; want 1 seeded from users.last_login", n)
	}
	signIn(t, h, "203.0.113.7", firefox133)
	if notices.count() != 1 {
		t.Fatalf("notices = %d; an account that signed in before the upgrade is not on its first sign-in", notices.count())
	}
}

// fullMFA enrols every account and accepts one code for one challenge.
type fullMFA struct{}

func (fullMFA) IsEnabled(context.Context, string) (bool, error)         { return true, nil }
func (fullMFA) CreateChallenge(context.Context, string) (string, error) { return "challenge-1", nil }
func (fullMFA) PeekChallenge(_ context.Context, id string) (string, error) {
	if id != "challenge-1" {
		return "", ErrMFAChallengeInvalid
	}
	return signInUserID, nil
}
func (fullMFA) VerifyForLogin(_ context.Context, _ string, code string) error {
	if code != "123456" {
		return ErrMFAInvalidCode
	}
	return nil
}
func (fullMFA) ConsumeChallenge(context.Context, string) (string, error) { return signInUserID, nil }

func TestPendingMFAChallengeRecordsNothingAndTheSecondStepRecordsOnce(t *testing.T) {
	h, _, database := newSignInFixture(t)
	h.mfa = fullMFA{}
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"username":"sam","password":"`+signInPassword+`"}`))
	req.Header.Set("User-Agent", firefox133)
	req.RemoteAddr = "203.0.113.7:40000"
	rec := httptest.NewRecorder()
	h.HandleLogin(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "mfaRequired") {
		t.Fatalf("password step = %d %s; want an MFA challenge", rec.Code, rec.Body.String())
	}
	if n := queryInt(t, database, `SELECT COUNT(*) FROM login_attempts WHERE user_id = ? AND succeeded = 1`, signInUserID); n != 0 {
		t.Fatalf("successful sign-ins while the challenge is pending = %d; want 0, nobody holds a session yet", n)
	}

	step := httptest.NewRequest(http.MethodPost, "/api/auth/login/mfa", strings.NewReader(`{"challengeId":"challenge-1","code":"123456"}`))
	step.Header.Set("User-Agent", firefox133)
	step.RemoteAddr = "203.0.113.7:40001"
	rec = httptest.NewRecorder()
	h.HandleLoginMFA(rec, step)
	cookie := sessionCookie(rec)
	if rec.Code != http.StatusOK || cookie == nil {
		t.Fatalf("second step = %d %s", rec.Code, rec.Body.String())
	}
	if n := queryInt(t, database, `SELECT COUNT(*) FROM login_attempts WHERE user_id = ? AND succeeded = 1 AND ip_address = '203.0.113.7'`, signInUserID); n != 1 {
		t.Fatalf("successful sign-ins after the second step = %d; want exactly 1", n)
	}
	var ip string
	if err := database.QueryRow(`SELECT COALESCE(ip_address, '') FROM sessions WHERE id = ?`, coreauth.SessionKey(cookie.Value)).Scan(&ip); err != nil || ip != "203.0.113.7" {
		t.Fatalf("second-step session ip = %q (%v); want it stamped", ip, err)
	}
}

func TestRecorderWithoutARequestRecordsButNeverNotifies(t *testing.T) {
	h, notices, database := newSignInFixture(t)
	signIn(t, h, "203.0.113.7", firefox133)
	rec := NewSignInRecorder(h.app, notices)
	sessionID, err := h.app.AuthService.CreateSessionContext(t.Context(), signInUserID)
	if err != nil {
		t.Fatal(err)
	}
	var port signin.Recorder = rec
	signin.Record(t.Context(), port, signin.RequestInfo{}, signin.SignIn{UserID: signInUserID, SessionID: sessionID})
	if n := queryInt(t, database, `SELECT COUNT(*) FROM login_attempts WHERE user_id = ? AND succeeded = 1 AND ip_address = 'unknown'`, signInUserID); n != 1 {
		t.Fatalf("plugin-issued sign-ins recorded = %d; want 1 with an unknown address", n)
	}
	if notices.count() != 0 {
		t.Fatalf("notices = %d; a sign-in with no client has no location to compare", notices.count())
	}
}

func TestTruncateAgentNeverSplitsARune(t *testing.T) {
	ua := strings.Repeat("a", maxStoredUserAgent-1) + "é" + "tail"
	got := truncateAgent(ua)
	if !utf8.ValidString(got) {
		t.Fatalf("truncated agent is not valid UTF-8: %q", got[len(got)-4:])
	}
	if len(got) > maxStoredUserAgent || len(got) != maxStoredUserAgent-1 {
		t.Fatalf("len = %d; want %d, the cut steps back before the two-byte rune", len(got), maxStoredUserAgent-1)
	}
	if short := "Firefox/133"; truncateAgent(short) != short {
		t.Fatal("a short agent changed")
	}
}

func TestNoNotifierStillRecords(t *testing.T) {
	h, _, database := newSignInFixture(t)
	h.notices = nil
	signIn(t, h, "203.0.113.7", firefox133)
	signIn(t, h, "198.51.100.20", firefox133)
	if n := queryInt(t, database, `SELECT COUNT(*) FROM login_attempts WHERE user_id = ? AND succeeded = 1`, signInUserID); n != 2 {
		t.Fatalf("successful attempts = %d with no in-app module; want 2", n)
	}
}

func TestFirstRunSetupIsRecordedAndMarked(t *testing.T) {
	h, _, database := newSignInFixtureSeeded(t, false)
	h.app.FirstRun = firstrun.NewWithToken("boot-token")
	req := httptest.NewRequest(http.MethodPost, "/api/auth/setup", strings.NewReader(`{"username":"root","password":"Str0ng-Setup-Passw0rd!"}`))
	req.Header.Set(firstrun.Header, "boot-token")
	req.Header.Set("User-Agent", firefox133)
	req.RemoteAddr = "203.0.113.7:40000"
	rec := httptest.NewRecorder()
	h.HandleSetup(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("setup = %d %s", rec.Code, rec.Body.String())
	}
	if n := queryInt(t, database, `SELECT COUNT(*) FROM login_attempts WHERE succeeded = 1 AND username = 'root' AND ip_address = '203.0.113.7'`); n != 1 {
		t.Fatalf("setup sign-ins recorded = %d; want 1", n)
	}
	if n := queryInt(t, database, `SELECT COUNT(*) FROM auth_sign_in_markers`); n != 1 {
		t.Fatalf("markers after setup = %d; want 1, so the second sign-in can be judged", n)
	}
}

func TestAMarkerWriteFailureReachesTheAuditLogAndNotTheUser(t *testing.T) {
	h, _, database := newSignInFixture(t)
	if _, err := database.Exec(`DROP TABLE auth_sign_in_markers`); err != nil {
		t.Fatalf("dropping markers: %v", err)
	}
	signIn(t, h, "203.0.113.7", firefox133)
	if n := queryInt(t, database, `SELECT COUNT(*) FROM login_attempts WHERE user_id = ? AND succeeded = 1`, signInUserID); n != 1 {
		t.Fatalf("the sign-in row = %d; want it kept", n)
	}
	if n := queryInt(t, database, `SELECT COUNT(*) FROM audit_logs WHERE action = 'login.marker_failed' AND entity_id = ?`, signInUserID); n != 1 {
		t.Fatalf("marker-failure audit rows = %d; want 1", n)
	}
}
