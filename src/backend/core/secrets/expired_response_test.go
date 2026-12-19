// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

const (
	testExpiredCode       i18n.MsgCode = "err.secrets_test.secret_expired"
	testExpiredHiddenCode i18n.MsgCode = "err.secrets_test.secret_expired_hidden"
)

func init() {
	msgs := i18n.Messages{}
	for _, lang := range []i18n.Lang{i18n.EN, i18n.NL, i18n.DE, i18n.ES, i18n.FR, i18n.PT} {
		msgs[lang] = map[i18n.MsgCode]string{testExpiredCode: "linked to %s, which expired", testExpiredHiddenCode: "linked to a secret that expired"}
	}
	if err := i18n.ModuleMessages.RegisterModule("secrets-test-expiry", msgs); err != nil {
		panic(err) // panic-ok: a test fixture code that cannot register is a broken test binary
	}
}

// viewerFunc is an ExpiredViewer answering from a function.
type viewerFunc func(userID, secretID string) bool

func (f viewerFunc) MayViewSecret(_ context.Context, userID, secretID string) bool {
	return f(userID, secretID)
}

type expiredBody struct {
	Error  string            `json:"error"`
	Code   string            `json:"code"`
	Data   map[string]string `json:"data"`
	Detail string            `json:"detail"`
}

func answerExpired(t *testing.T, viewer ExpiredViewer, userID string, err error) (*httptest.ResponseRecorder, expiredBody) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/x", nil)
	if userID != "" {
		req = req.WithContext(context.WithValue(req.Context(), auth.UserContextKey, &auth.User{ID: userID}))
	}
	rec := httptest.NewRecorder()
	if !RespondExpired(rec, req, viewer, testExpiredCode, testExpiredHiddenCode, err) {
		t.Fatal("an expiry refusal was not answered")
	}
	var body expiredBody
	if jerr := json.Unmarshal(rec.Body.Bytes(), &body); jerr != nil {
		t.Fatal(jerr)
	}
	return rec, body
}

// TestRespondExpiredNamesTheSecretOnlyToAViewer: someone who may view the expired secret gets the
// caller's code naming it; anyone else, an anonymous request or a missing vault gets the hidden
// code with no name anywhere in the answer. Any other error is left to the caller.
func TestRespondExpiredNamesTheSecretOnlyToAViewer(t *testing.T) {
	err := fmt.Errorf("reading registry password: %w", &SecretExpiredError{Name: "REG_PASS", ID: "s1"})
	viewer := viewerFunc(func(userID, secretID string) bool { return userID == "alice" && secretID == "s1" })

	rec, body := answerExpired(t, viewer, "alice", err)
	if rec.Code != http.StatusConflict || body.Code != string(testExpiredCode) ||
		!strings.Contains(body.Error, "REG_PASS") || body.Data["secret"] != "REG_PASS" {
		t.Fatalf("viewer's answer = %d %+v, want 409 naming REG_PASS", rec.Code, body)
	}
	for _, c := range []struct {
		name   string
		viewer ExpiredViewer
		user   string
	}{{"non-viewer", viewer, "bob"}, {"anonymous", viewer, ""}, {"no vault", nil, "alice"}} {
		rec, body := answerExpired(t, c.viewer, c.user, err)
		if rec.Code != http.StatusConflict || body.Code != string(testExpiredHiddenCode) || strings.Contains(rec.Body.String(), "REG_PASS") {
			t.Fatalf("%s answer = %d %s, want 409 hidden code and no name", c.name, rec.Code, rec.Body.String())
		}
	}

	rec = httptest.NewRecorder()
	if RespondExpired(rec, httptest.NewRequest(http.MethodPost, "/x", nil), viewer, testExpiredCode, testExpiredHiddenCode, errors.New("something else")) || rec.Body.Len() != 0 {
		t.Fatal("a non-expiry error was answered as an expiry")
	}
}

// TestMayViewSecretFollowsFolderGrants: the vault's own view rule decides, folder grants included.
func TestMayViewSecretFollowsFolderGrants(t *testing.T) {
	view := []rbac.Permission{rbac.PermSecretsView}
	svc, database := envFixture(t, envAuthz{perms: map[string]map[string][]rbac.Permission{
		"admin": {"": everything, "envAAA": everything},
		"bob":   {"": view, "envAAA": view},
	}, roles: map[string][]string{"admin": {"r-ops"}}})
	if _, err := database.Exec("INSERT INTO roles (id, name) VALUES ('r-ops', 'r-ops')"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.SetFolderGrants(context.Background(), "admin", "vault", []FolderGrant{{PrincipalType: "role", PrincipalID: "r-ops", Action: "view"}}); err != nil {
		t.Fatal(err)
	}
	placeSecret(t, database, "s1", "ROOT_TOKEN", "envAAA", "vault")
	ctx := context.Background()
	if !svc.MayViewSecret(ctx, "admin", "s1") || svc.MayViewSecret(ctx, "bob", "s1") || svc.MayViewSecret(ctx, "admin", "missing") {
		t.Fatal("MayViewSecret does not follow the folder grant")
	}
}
