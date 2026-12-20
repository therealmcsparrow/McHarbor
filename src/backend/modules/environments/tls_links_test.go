// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package environments

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/docker"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
)

type tlsAllowAll struct{}

func (tlsAllowAll) HasPermission(context.Context, string, string, rbac.Permission) (bool, error) {
	return true, nil
}

type tlsDenyAll struct{}

func (tlsDenyAll) HasPermission(context.Context, string, string, rbac.Permission) (bool, error) {
	return false, nil
}

type tlsLinkFixture struct {
	db     *sql.DB
	enc    *encryption.Service
	svc    *Service
	vault  *coresecrets.Service
	secret *coresecrets.Secret
}

func newTLSLinkFixture(t *testing.T) *tlsLinkFixture {
	t.Helper()
	dir := t.TempDir()
	database, err := sql.Open("sqlite", "file:"+filepath.Join(dir, "tls.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := database.Close(); err != nil {
			t.Errorf("closing db: %v", err)
		}
	})
	if err := db.Migrate(database, db.DriverSQLite); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	enc, err := encryption.New(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	mustExec(t, database, "INSERT INTO users (id, username, password_hash) VALUES ('user1', 'user1', 'x')")
	caOwn, err := enc.Encrypt("own-ca")
	if err != nil {
		t.Fatal(err)
	}
	mustExec(t, database, `INSERT INTO environments (id, name, connection_type, host, port, tls_ca)
		VALUES ('e1', 'prod', 'tls', 'daemon', 2376, ?)`, caOwn)
	vault := coresecrets.NewService(database, enc, tlsAllowAll{})
	sec, _, err := vault.Create(t.Context(), "user1", "", coresecrets.CreateRequest{
		Name: "PROD_CA", Scope: coresecrets.ScopeGlobal, Value: "vault-ca-pem",
	})
	if err != nil {
		t.Fatalf("creating secret: %v", err)
	}
	svc := NewService(database, docker.NewClientPool(database, nil, slog.Default()), nil, enc).WithAuthorizer(tlsAllowAll{})
	return &tlsLinkFixture{db: database, enc: enc, svc: svc, vault: vault, secret: sec}
}

// columns reads the CA's own value and pointer straight from the row.
func (f *tlsLinkFixture) caColumns(t *testing.T) (value, pointer string) {
	t.Helper()
	var v, p sql.NullString
	if err := f.db.QueryRow("SELECT tls_ca, tls_ca_secret_id FROM environments WHERE id = 'e1'").Scan(&v, &p); err != nil {
		t.Fatal(err)
	}
	return v.String, p.String
}

func (f *tlsLinkFixture) references(t *testing.T) int {
	t.Helper()
	var n int
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM secret_references
		WHERE resource_type = 'link:environments' AND resource_id = 'e1' AND environment_id = 'e1'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (f *tlsLinkFixture) link(t *testing.T) *Environment {
	t.Helper()
	env, change, err := f.svc.UpdateAs(t.Context(), "user1", "e1", UpdateRequest{TLSCaSecretID: f.secret.ID})
	if err != nil {
		t.Fatalf("linking: %v", err)
	}
	if change.Linked["tls_ca"] != f.secret.ID {
		t.Fatalf("change = %+v, want tls_ca linked", change)
	}
	return env
}

// TestTLSLinkPointsTheFieldAtTheSecretAndShowsOnlyItsName: a link replaces the own value,
// records one reference carrying the environment, and the response names the secret only.
func TestTLSLinkPointsTheFieldAtTheSecretAndShowsOnlyItsName(t *testing.T) {
	f := newTLSLinkFixture(t)
	env := f.link(t)
	value, pointer := f.caColumns(t)
	if value != "" || pointer != f.secret.ID {
		t.Fatalf("columns = (%q, %q), want the own value cleared and the pointer set", value, pointer)
	}
	if env.TLSCaLink == nil || env.TLSCaLink.Name != "PROD_CA" || env.TLSCertLink != nil {
		t.Fatalf("link views = %+v / %+v", env.TLSCaLink, env.TLSCertLink)
	}
	if n := f.references(t); n != 1 {
		t.Fatalf("references = %d, want 1", n)
	}
	raw, err := json.Marshal(env)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "vault-ca-pem") {
		t.Fatalf("the response carries the secret value: %s", raw)
	}
	read, err := f.vault.ReadCredential(t.Context(), tlsTarget("e1", "prod", "tls_ca"), sql.NullString{String: pointer, Valid: true}, "")
	if err != nil || read != "vault-ca-pem" {
		t.Fatalf("read through the link = %q, %v", read, err)
	}
}

// TestTLSEditWithoutTheFieldKeepsTheLink: renaming, or sending an empty CA, leaves the link.
func TestTLSEditWithoutTheFieldKeepsTheLink(t *testing.T) {
	f := newTLSLinkFixture(t)
	f.link(t)
	name, empty := "prod-2", ""
	env, change, err := f.svc.UpdateAs(t.Context(), "user1", "e1", UpdateRequest{Name: &name, TLSCa: &empty})
	if err != nil {
		t.Fatal(err)
	}
	if _, pointer := f.caColumns(t); pointer != f.secret.ID || env.TLSCaLink == nil {
		t.Fatalf("pointer = %q, view = %+v; the link was dropped", pointer, env.TLSCaLink)
	}
	if len(change.Linked) != 0 || len(change.Unlinked) != 0 {
		t.Fatalf("change = %+v, want none", change)
	}
}

// TestTLSOwnValueOnALinkedFieldDropsTheLinkAndKeepsTheSecret.
func TestTLSOwnValueOnALinkedFieldDropsTheLinkAndKeepsTheSecret(t *testing.T) {
	f := newTLSLinkFixture(t)
	f.link(t)
	own := "-----BEGIN CERTIFICATE-----\nnew\n-----END CERTIFICATE-----"
	env, change, err := f.svc.UpdateAs(t.Context(), "user1", "e1", UpdateRequest{TLSCa: &own})
	if err != nil {
		t.Fatal(err)
	}
	value, pointer := f.caColumns(t)
	if value == "" || pointer != "" || env.TLSCaLink != nil {
		t.Fatalf("columns = (%q, %q), view %+v; want the own value and no link", value, pointer, env.TLSCaLink)
	}
	if n := f.references(t); n != 0 {
		t.Fatalf("references = %d, want 0", n)
	}
	if len(change.Unlinked) != 1 || change.Unlinked[0] != "tls_ca" {
		t.Fatalf("change = %+v", change)
	}
	if _, err := f.vault.ByID(t.Context(), f.secret.ID); err != nil {
		t.Fatalf("the user secret went with the link: %v", err)
	}
}

// TestTLSUnlinkLeavesTheFieldEmpty.
func TestTLSUnlinkLeavesTheFieldEmpty(t *testing.T) {
	f := newTLSLinkFixture(t)
	f.link(t)
	env, change, err := f.svc.UpdateAs(t.Context(), "user1", "e1", UpdateRequest{TLSCaUnlink: true})
	if err != nil {
		t.Fatal(err)
	}
	value, pointer := f.caColumns(t)
	if value != "" || pointer != "" || env.TLSCaLink != nil || f.references(t) != 0 {
		t.Fatalf("columns = (%q, %q), view %+v; want an empty field", value, pointer, env.TLSCaLink)
	}
	if len(change.Unlinked) != 1 {
		t.Fatalf("change = %+v", change)
	}
}

// TestTLSRefusedRequestsWriteNothing: two asks for one field, and a link the caller may not
// make, are refused before the row or the own value changes.
func TestTLSRefusedRequestsWriteNothing(t *testing.T) {
	f := newTLSLinkFixture(t)
	own, name := "pem", "renamed"
	_, _, err := f.svc.UpdateAs(t.Context(), "user1", "e1", UpdateRequest{Name: &name, TLSCa: &own, TLSCaSecretID: f.secret.ID})
	if !errors.Is(err, ErrTLSLinkAndValue) {
		t.Fatalf("value and link: err = %v", err)
	}
	if _, _, err := f.svc.UpdateAs(t.Context(), "user1", "e1", UpdateRequest{TLSKeyUnlink: true, TLSKeySecretID: f.secret.ID}); !errors.Is(err, ErrTLSLinkAndValue) {
		t.Fatalf("unlink and link: err = %v", err)
	}
	denied := NewService(f.db, docker.NewClientPool(f.db, nil, slog.Default()), nil, f.enc).WithAuthorizer(tlsDenyAll{})
	if _, _, err := denied.UpdateAs(t.Context(), "user1", "e1", UpdateRequest{Name: &name, TLSCaSecretID: f.secret.ID}); !errors.Is(err, coresecrets.ErrLinkScopeDenied) {
		t.Fatalf("denied link: err = %v", err)
	}
	if _, _, err := f.svc.UpdateAs(t.Context(), "user1", "e1", UpdateRequest{TLSCertSecretID: "nope"}); !errors.Is(err, coresecrets.ErrNotFound) {
		t.Fatalf("unknown secret: err = %v", err)
	}
	value, pointer := f.caColumns(t)
	var got string
	if err := f.db.QueryRow("SELECT name FROM environments WHERE id = 'e1'").Scan(&got); err != nil {
		t.Fatal(err)
	}
	if value == "" || pointer != "" || got != "prod" || f.references(t) != 0 {
		t.Fatalf("a refused request wrote: value %q pointer %q name %q", value, pointer, got)
	}
	noVault := NewService(f.db, docker.NewClientPool(f.db, nil, slog.Default()), nil, f.enc)
	if _, _, err := noVault.UpdateAs(t.Context(), "user1", "e1", UpdateRequest{TLSCaSecretID: f.secret.ID}); !errors.Is(err, coresecrets.ErrLinkScopeDenied) {
		t.Fatalf("no vault: err = %v", err)
	}
}

func TestTLSLinkErrorStatus(t *testing.T) {
	cases := []struct {
		err    error
		status int
	}{
		{coresecrets.ErrLinkScopeDenied, http.StatusForbidden},
		{coresecrets.ErrLinkSystemSecret, http.StatusBadRequest},
		{ErrTLSLinkAndValue, http.StatusBadRequest},
		{coresecrets.ErrReferenceText, http.StatusBadRequest},
		{coresecrets.ErrLinkedSecretMissing, http.StatusConflict},
		{coresecrets.ErrNotFound, http.StatusNotFound},
	}
	for _, c := range cases {
		if _, status, ok := tlsLinkErrorStatus(c.err); !ok || status != c.status {
			t.Errorf("%v: status %d ok %v, want %d", c.err, status, ok, c.status)
		}
	}
	if _, _, ok := tlsLinkErrorStatus(errors.New("other")); ok {
		t.Error("an unrelated error was mapped")
	}
}

// TestRedactConnectionHidesTLSLinks: a viewer learns no secret name from an environment.
func TestRedactConnectionHidesTLSLinks(t *testing.T) {
	env := &Environment{TLSCaLink: &coresecrets.LinkView{SecretID: "s"}, TLSCertLink: &coresecrets.LinkView{}, TLSKeyLink: &coresecrets.LinkView{}}
	redactConnection(env)
	if env.TLSCaLink != nil || env.TLSCertLink != nil || env.TLSKeyLink != nil {
		t.Fatalf("links survived redaction: %+v", env)
	}
}
