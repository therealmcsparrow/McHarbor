// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package containers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/auth"
)

// TestSecretPathRevealHonoursADenyOnSecretsReveal: the file browser lets a caller into the
// secret mount only when they hold secrets.reveal. That check read roles only, so a user
// denied secrets.reveal could still read plaintext credentials through the Files tab.
func TestSecretPathRevealHonoursADenyOnSecretsReveal(t *testing.T) {
	f := newRevealFixture(t)
	for _, q := range []string{
		`INSERT INTO users (id, username, password_hash) VALUES ('rev', 'rev', 'x')`,
		`INSERT INTO roles (id, name, permissions) VALUES ('r-rev', 'r-rev', '["secrets.reveal"]')`,
		`INSERT INTO user_roles (id, user_id, role_id, environment_id) VALUES ('ur9', 'rev', 'r-rev', 'envA')`,
	} {
		if _, err := f.db.Exec(q); err != nil {
			t.Fatalf("seed %q: %v", q, err)
		}
	}
	can := func() bool {
		req := httptest.NewRequest(http.MethodGet, "/containers/c1/files?env=envA", nil)
		req = req.WithContext(context.WithValue(req.Context(), auth.UserContextKey, &auth.User{ID: "rev", Username: "rev"}))
		return f.h.canRevealSecrets(req, "envA")
	}

	if !can() {
		t.Fatal("a secrets.reveal holder was refused before any deny")
	}
	if _, err := f.db.Exec(`INSERT INTO user_permissions (id, user_id, permission_key, effect, granted_by) VALUES ('d1', 'rev', 'secrets.reveal', 'deny', 'admin')`); err != nil {
		t.Fatal(err)
	}
	if can() {
		t.Fatal("a user denied secrets.reveal still reached the secret mount")
	}
}

// TestFileBrowserSystemManageHonoursADeny: the protected-path check for McHarbor's own data
// asks for global system.manage in the handler, and a deny on it must refuse.
func TestFileBrowserSystemManageHonoursADeny(t *testing.T) {
	f := newProtectedFixture(t)
	hold := func() bool {
		req := httptest.NewRequest(http.MethodGet, "/containers/c1/files?env=envA", nil)
		req = req.WithContext(context.WithValue(req.Context(), auth.UserContextKey, &auth.User{ID: "admin", Username: "admin"}))
		return f.h.holdsSystemManage(req)
	}
	if !hold() {
		t.Fatal("a system.manage holder was refused before any deny")
	}
	if _, err := f.db.Exec(`INSERT INTO user_permissions (id, user_id, permission_key, effect, granted_by) VALUES ('d1', 'admin', 'system.manage', 'deny', 'admin')`); err != nil {
		t.Fatal(err)
	}
	if hold() {
		t.Fatal("a user denied system.manage still passed the protected-path check")
	}
}

// TestRecreateSecretUseHonoursADeny: a vault reference typed into a recreate needs secrets.use,
// and a deny on it must refuse.
func TestRecreateSecretUseHonoursADeny(t *testing.T) {
	f := newRevealFixture(t)
	for _, q := range []string{
		`INSERT INTO users (id, username, password_hash) VALUES ('usr', 'usr', 'x')`,
		`INSERT INTO roles (id, name, permissions) VALUES ('r-usr', 'r-usr', '["*"]')`,
		`INSERT INTO user_roles (id, user_id, role_id, environment_id) VALUES ('ur8', 'usr', 'r-usr', NULL)`,
	} {
		if _, err := f.db.Exec(q); err != nil {
			t.Fatalf("seed %q: %v", q, err)
		}
	}
	check := secretUseCheck(f.h.app.RBACService)
	if ok, err := check(context.Background(), "usr", "envA"); err != nil || !ok {
		t.Fatalf("before any deny: %v, %v; want true", ok, err)
	}
	if _, err := f.db.Exec(`INSERT INTO user_permissions (id, user_id, permission_key, effect, granted_by) VALUES ('d2', 'usr', 'secrets.use', 'deny', 'admin')`); err != nil {
		t.Fatal(err)
	}
	if ok, err := check(context.Background(), "usr", "envA"); err != nil || ok {
		t.Fatalf("with a deny on secrets.use: %v, %v; want false", ok, err)
	}
}
