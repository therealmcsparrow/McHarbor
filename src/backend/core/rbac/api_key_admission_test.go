// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package rbac

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/therealmcsparrow/mcharbor/core/apikeyusage"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
)

const admissionTestToken = "mch_admissiontesttoken0000000000000000000000000000"

type recordingSink struct {
	mu     sync.Mutex
	events []apikeyusage.Event
}

func (s *recordingSink) Record(e apikeyusage.Event) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, e)
}

// openAdmissionDB migrates a fresh database and seeds one user with one key. expiresAt "" means no expiry.
func openAdmissionDB(t *testing.T, expiresAt string) *sql.DB {
	t.Helper()
	database, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "admission.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := database.Close(); err != nil {
			t.Errorf("closing test database: %v", err)
		}
	})
	if err := db.Migrate(database, db.DriverSQLite); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`INSERT INTO users (id, username, password_hash) VALUES ('u1', 'carlo', 'x')`); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(admissionTestToken))
	var expires any
	if expiresAt != "" {
		expires = expiresAt
	}
	if _, err := database.Exec(`INSERT INTO api_keys (id, user_id, name, key_hash, key_prefix, scopes, expires_at, is_active)
		VALUES ('k1', 'u1', 'ci', ?, 'mch_admissi...', '["volumes.view"]', ?, 1)`, hex.EncodeToString(sum[:]), expires); err != nil {
		t.Fatal(err)
	}
	return database
}

// serveWithAdmissions runs one Bearer request through the middleware and reports the response and whether next ran.
func serveWithAdmissions(t *testing.T, database *sql.DB, reg *APIKeyAdmissionRegistry, sink *recordingSink) (*httptest.ResponseRecorder, bool) {
	t.Helper()
	reached := false
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reached = APIKeyFromContext(r.Context()) != nil
		w.WriteHeader(http.StatusNoContent)
	})
	usage := &UsageRecording{Sink: sink}
	mw := APIKeyMiddleware(database, auth.NewService(database), usage, reg)
	req := httptest.NewRequest(http.MethodGet, "/api/volumes", nil)
	req.Header.Set("Authorization", "Bearer "+admissionTestToken)
	rec := httptest.NewRecorder()
	mw(next).ServeHTTP(rec, req)
	return rec, reached
}

// TestAPIKeyAdmissionAbsenceIsValid: no registry and an empty registry both admit, so a host
// without the api_keys module keeps authenticating keys exactly as before.
func TestAPIKeyAdmissionAbsenceIsValid(t *testing.T) {
	database := openAdmissionDB(t, "")
	for name, reg := range map[string]*APIKeyAdmissionRegistry{"nil": nil, "empty": NewAPIKeyAdmissionRegistry()} {
		rec, reached := serveWithAdmissions(t, database, reg, &recordingSink{})
		if rec.Code != http.StatusNoContent || !reached {
			t.Fatalf("%s registry: status %d reached %v, want 204 and the handler", name, rec.Code, reached)
		}
	}
}

// TestAPIKeyAdmissionRunsInOrderAndFirstDenialWins guards ordering: registration order, and a
// denial stops the chain so a later check never sees a request already refused.
func TestAPIKeyAdmissionRunsInOrderAndFirstDenialWins(t *testing.T) {
	database := openAdmissionDB(t, "")
	reg := NewAPIKeyAdmissionRegistry()
	var ran []string
	mustRegister(t, reg, "first", func(_ *http.Request, keyID string) (*APIKeyDenial, error) {
		ran = append(ran, "first:"+keyID)
		return nil, nil
	})
	mustRegister(t, reg, "second", func(*http.Request, string) (*APIKeyDenial, error) {
		ran = append(ran, "second")
		return &APIKeyDenial{Status: http.StatusForbidden, Code: i18n.ErrForbidden, Outcome: apikeyusage.OutcomeIPDenied}, nil
	})
	mustRegister(t, reg, "third", func(*http.Request, string) (*APIKeyDenial, error) {
		ran = append(ran, "third")
		return nil, nil
	})
	if _, reached := serveWithAdmissions(t, database, reg, &recordingSink{}); reached {
		t.Fatal("a denied request reached the handler")
	}
	if want := []string{"first:k1", "second"}; !slices.Equal(ran, want) {
		t.Fatalf("checks ran %v, want %v", ran, want)
	}

	// Re-registering a name replaces it in place, so a remount never stacks a duplicate check.
	ran = nil
	mustRegister(t, reg, "second", func(*http.Request, string) (*APIKeyDenial, error) {
		ran = append(ran, "second-v2")
		return nil, nil
	})
	if _, reached := serveWithAdmissions(t, database, reg, &recordingSink{}); !reached {
		t.Fatal("after replacement nothing denies, the handler must run")
	}
	if want := []string{"first:k1", "second-v2", "third"}; !slices.Equal(ran, want) {
		t.Fatalf("checks ran %v, want %v", ran, want)
	}

	if err := reg.Register("", func(*http.Request, string) (*APIKeyDenial, error) { return nil, nil }); !errors.Is(err, ErrAdmissionNoName) {
		t.Fatalf("unnamed check: %v, want ErrAdmissionNoName", err)
	}
	if err := reg.Register("x", nil); !errors.Is(err, ErrAdmissionNoCheck) {
		t.Fatalf("nil check: %v, want ErrAdmissionNoCheck", err)
	}
}

// TestAPIKeyAdmissionDenialAnswersAndRecordsWithoutTouchingTheKey guards the IP-denial path:
// the check's status and code reach the client, the usage history gets the denial with its
// real status, and a refused request does not advance the key's last-used time.
func TestAPIKeyAdmissionDenialAnswersAndRecordsWithoutTouchingTheKey(t *testing.T) {
	database := openAdmissionDB(t, "")
	reg := NewAPIKeyAdmissionRegistry()
	mustRegister(t, reg, "ip", func(*http.Request, string) (*APIKeyDenial, error) {
		return &APIKeyDenial{Status: http.StatusForbidden, Code: i18n.ErrForbidden, Outcome: apikeyusage.OutcomeIPDenied}, nil
	})
	sink := &recordingSink{}
	rec, reached := serveWithAdmissions(t, database, reg, sink)
	if reached || rec.Code != http.StatusForbidden {
		t.Fatalf("status %d reached %v, want 403 without the handler", rec.Code, reached)
	}
	if !strings.Contains(rec.Body.String(), string(i18n.ErrForbidden)) {
		t.Fatalf("body %s does not carry the denial code", rec.Body.String())
	}
	if len(sink.events) != 1 || sink.events[0].Outcome != apikeyusage.OutcomeIPDenied || sink.events[0].StatusCode != http.StatusForbidden || sink.events[0].APIKeyID != "k1" {
		t.Fatalf("usage events = %+v, want one ip_denied 403 for k1", sink.events)
	}
	var lastUsed sql.NullString
	if err := database.QueryRow(`SELECT last_used_at FROM api_keys WHERE id = 'k1'`).Scan(&lastUsed); err != nil {
		t.Fatal(err)
	}
	if lastUsed.Valid {
		t.Fatalf("last_used_at = %q after a refused request, want NULL", lastUsed.String)
	}
}

// TestAPIKeyAdmissionErrorFailsClosed: a check that cannot decide refuses the request.
func TestAPIKeyAdmissionErrorFailsClosed(t *testing.T) {
	database := openAdmissionDB(t, "")
	reg := NewAPIKeyAdmissionRegistry()
	mustRegister(t, reg, "broken", func(*http.Request, string) (*APIKeyDenial, error) {
		return nil, errors.New("database is gone")
	})
	rec, reached := serveWithAdmissions(t, database, reg, &recordingSink{})
	if reached || rec.Code != http.StatusInternalServerError {
		t.Fatalf("status %d reached %v, want 500 without the handler", rec.Code, reached)
	}
}

// TestAPIKeyAdmissionRunsAfterTheExpiryCheck: an expired key is refused as expired before any
// admission check sees it, so the recorded outcome stays the truthful one.
func TestAPIKeyAdmissionRunsAfterTheExpiryCheck(t *testing.T) {
	database := openAdmissionDB(t, time.Now().UTC().Add(-time.Hour).Format(time.RFC3339))
	reg := NewAPIKeyAdmissionRegistry()
	called := false
	mustRegister(t, reg, "ip", func(*http.Request, string) (*APIKeyDenial, error) {
		called = true
		return &APIKeyDenial{Status: http.StatusForbidden, Code: i18n.ErrForbidden, Outcome: apikeyusage.OutcomeIPDenied}, nil
	})
	sink := &recordingSink{}
	rec, _ := serveWithAdmissions(t, database, reg, sink)
	if rec.Code != http.StatusUnauthorized || called {
		t.Fatalf("status %d, admission called %v; want 401 before admission", rec.Code, called)
	}
	if len(sink.events) != 1 || sink.events[0].Outcome != apikeyusage.OutcomeExpired {
		t.Fatalf("usage events = %+v, want one expired", sink.events)
	}
}

func mustRegister(t *testing.T, reg *APIKeyAdmissionRegistry, name string, check APIKeyAdmission) {
	t.Helper()
	if err := reg.Register(name, check); err != nil {
		t.Fatalf("Register(%s): %v", name, err)
	}
}
