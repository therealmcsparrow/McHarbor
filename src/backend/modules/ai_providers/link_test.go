// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package ai_providers

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/plugin"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
)

type allowAll struct{}

func (allowAll) HasPermission(context.Context, string, string, rbac.Permission) (bool, error) {
	return true, nil
}

type fakeClient struct{ plugin.AIAdapterClient }

type fakeSource struct{}

func (fakeSource) AIAdapter(string) (plugin.AIAdapterClient, plugin.AIAdapterSpec, bool) {
	return fakeClient{}, plugin.AIAdapterSpec{}, true
}

type linkFixture struct {
	svc       *Service
	vault     *coresecrets.Service
	db        *sql.DB
	keySecret *coresecrets.Secret
	csSecret  *coresecrets.Secret
	ctx       context.Context
}

func newLinkFixture(t *testing.T) *linkFixture {
	t.Helper()
	dir := t.TempDir()
	database, err := sql.Open("sqlite", "file:"+filepath.Join(dir, "a.db")+"?_pragma=foreign_keys(1)")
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
	enc, err := encryption.New(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec("INSERT INTO users (id, username, password_hash) VALUES ('user1', 'user1', 'x')"); err != nil {
		t.Fatal(err)
	}
	vault := coresecrets.NewService(database, enc, allowAll{})
	mk := func(name, value string) *coresecrets.Secret {
		sec, _, err := vault.Create(t.Context(), "user1", "", coresecrets.CreateRequest{
			Name: name, Scope: coresecrets.ScopeGlobal, Value: value,
		})
		if err != nil {
			t.Fatalf("creating secret %s: %v", name, err)
		}
		return sec
	}
	return &linkFixture{
		svc:       NewService(database, enc, fakeSource{}).WithAuthorizer(allowAll{}),
		vault:     vault,
		db:        database,
		keySecret: mk("OPENAI_KEY", "key-v1"),
		csSecret:  mk("OAUTH_CS", "cs-v1"),
		ctx:       t.Context(),
	}
}

func (f *linkFixture) linkedConnection(t *testing.T) *AIProviderConnection {
	t.Helper()
	conn, err := f.svc.Create(f.ctx, "user1", CreateAIProviderInput{
		Name: "openai", ProviderType: "openai", APIKeySecretID: f.keySecret.ID, AuthMethod: AuthMethodAPIKey,
		OAuth: &AIProviderOAuthInput{ClientID: "cid", ClientSecretSecretID: f.csSecret.ID},
	})
	if err != nil {
		t.Fatalf("creating linked connection: %v", err)
	}
	return conn
}

func (f *linkFixture) clientSecret(t *testing.T, id string) (string, error) {
	t.Helper()
	row, err := f.svc.loadOAuthRow(f.ctx, id)
	if err != nil || row == nil {
		t.Fatalf("loading oauth row: %v %v", row, err)
	}
	return f.svc.readClientSecret(f.ctx, row)
}

func (f *linkFixture) apiKey(t *testing.T, conn *AIProviderConnection) (string, error) {
	t.Helper()
	cfg, err := f.svc.PlaintextConfig(f.ctx, conn)
	if err != nil {
		return "", err
	}
	return cfg["api_key"], nil
}

func TestAIProviderLinkThenUseSendsSecretValue(t *testing.T) {
	f := newLinkFixture(t)
	conn := f.linkedConnection(t)

	if got, err := f.apiKey(t, conn); err != nil || got != "key-v1" {
		t.Fatalf("api key = %q %v, want key-v1", got, err)
	}
	if got, err := f.clientSecret(t, conn.ID); err != nil || got != "cs-v1" {
		t.Fatalf("client secret = %q %v, want cs-v1", got, err)
	}
	for _, id := range []string{f.keySecret.ID, f.csSecret.ID} {
		if _, _, err := f.vault.Rotate(f.ctx, "user1", "", id, coresecrets.RotateRequest{Value: "rotated-" + id}); err != nil {
			t.Fatalf("rotating: %v", err)
		}
	}
	if got, err := f.apiKey(t, conn); err != nil || got != "rotated-"+f.keySecret.ID {
		t.Fatalf("api key after rotate = %q %v", got, err)
	}
	if got, err := f.clientSecret(t, conn.ID); err != nil || got != "rotated-"+f.csSecret.ID {
		t.Fatalf("client secret after rotate = %q %v", got, err)
	}
}

func TestAIProviderSaveWithoutFieldKeepsLink(t *testing.T) {
	f := newLinkFixture(t)
	conn := f.linkedConnection(t)

	name := "renamed"
	empty := ""
	inputs := []UpdateAIProviderInput{
		{Name: &name},
		{APIKey: &empty, OAuth: &AIProviderOAuthInput{ClientID: "cid", ClientSecret: ""}},
	}
	for _, in := range inputs {
		if _, _, err := f.svc.Update(f.ctx, "user1", conn.ID, in); err != nil {
			t.Fatalf("update: %v", err)
		}
		got, err := f.svc.ByID(f.ctx, conn.ID)
		if err != nil || got.APIKeyLink == nil || got.OAuth == nil || got.OAuth.ClientSecretLink == nil {
			t.Fatalf("link lost after %+v: %+v %v", in, got, err)
		}
	}
	if got, err := f.apiKey(t, conn); err != nil || got != "key-v1" {
		t.Fatalf("api key = %q %v", got, err)
	}
	if got, err := f.clientSecret(t, conn.ID); err != nil || got != "cs-v1" {
		t.Fatalf("client secret = %q %v", got, err)
	}
}

func TestAIProviderOwnValueOnLinkedFieldUnlinksAndLeavesSecret(t *testing.T) {
	f := newLinkFixture(t)
	conn := f.linkedConnection(t)

	own := "own-key"
	_, changes, err := f.svc.Update(f.ctx, "user1", conn.ID, UpdateAIProviderInput{
		APIKey: &own,
		OAuth:  &AIProviderOAuthInput{ClientID: "cid", ClientSecret: "own-cs"},
	})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if !changes.APIKey.Unlinked || !changes.ClientSecret.Unlinked {
		t.Fatalf("changes = %+v, want both implicit unlinks reported", changes)
	}
	got, err := f.svc.ByID(f.ctx, conn.ID)
	if err != nil || got.APIKeyLink != nil || got.OAuth.ClientSecretLink != nil {
		t.Fatalf("links remain: %+v %v", got, err)
	}
	if v, err := f.apiKey(t, got); err != nil || v != "own-key" {
		t.Fatalf("api key = %q %v", v, err)
	}
	if v, err := f.clientSecret(t, conn.ID); err != nil || v != "own-cs" {
		t.Fatalf("client secret = %q %v", v, err)
	}
	for _, sec := range []*coresecrets.Secret{f.keySecret, f.csSecret} {
		now, err := f.vault.ByID(f.ctx, sec.ID)
		if err != nil || now.Version != sec.Version {
			t.Fatalf("secret %s version = %v (%v), want unchanged %d", sec.Name, now, err, sec.Version)
		}
		refs, err := f.vault.LinkReferences(f.ctx, sec.ID)
		if err != nil || len(refs) != 0 {
			t.Fatalf("link references of %s = %v %v", sec.Name, refs, err)
		}
	}
}

func TestAIProviderUnlinkLeavesFieldEmpty(t *testing.T) {
	f := newLinkFixture(t)
	conn := f.linkedConnection(t)
	if _, _, err := f.svc.Update(f.ctx, "user1", conn.ID, UpdateAIProviderInput{
		APIKeyUnlink: true,
		OAuth:        &AIProviderOAuthInput{ClientID: "cid", ClientSecretUnlink: true},
	}); err != nil {
		t.Fatalf("update: %v", err)
	}
	got, err := f.svc.ByID(f.ctx, conn.ID)
	if err != nil || got.APIKeyLink != nil || got.HasAPIKey {
		t.Fatalf("api key still set: %+v %v", got, err)
	}
	if v, err := f.clientSecret(t, conn.ID); err != nil || v != "" {
		t.Fatalf("client secret = %q %v, want empty", v, err)
	}
}

func TestAIProviderResponseHasLinkNotValue(t *testing.T) {
	f := newLinkFixture(t)
	conn := f.linkedConnection(t)

	list, err := f.svc.List(f.ctx)
	if err != nil || len(list) != 1 {
		t.Fatalf("list = %v %v", list, err)
	}
	for _, v := range []any{list[0], conn} {
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		body := string(raw)
		if strings.Contains(body, "key-v1") || strings.Contains(body, "cs-v1") {
			t.Fatalf("response carries a value: %s", body)
		}
		var decoded struct {
			HasAPIKey  bool `json:"hasApiKey"`
			APIKeyLink *struct {
				SecretID string `json:"secretId"`
				Name     string `json:"name"`
				Version  int    `json:"version"`
			} `json:"apiKeyLink"`
			OAuth *struct {
				HasClientSecret  bool `json:"hasClientSecret"`
				ClientSecretLink *struct {
					SecretID string `json:"secretId"`
				} `json:"clientSecretLink"`
			} `json:"oauth"`
		}
		if err := json.Unmarshal(raw, &decoded); err != nil {
			t.Fatal(err)
		}
		if !decoded.HasAPIKey || decoded.APIKeyLink == nil || decoded.APIKeyLink.SecretID != f.keySecret.ID ||
			decoded.APIKeyLink.Name != "OPENAI_KEY" || decoded.APIKeyLink.Version != 1 {
			t.Fatalf("apiKeyLink wrong in %s", body)
		}
		if decoded.OAuth == nil || !decoded.OAuth.HasClientSecret || decoded.OAuth.ClientSecretLink == nil ||
			decoded.OAuth.ClientSecretLink.SecretID != f.csSecret.ID {
			t.Fatalf("clientSecretLink wrong in %s", body)
		}
	}
}

func TestAIProviderMissingLinkedSecretErrorNamesIt(t *testing.T) {
	f := newLinkFixture(t)
	conn := f.linkedConnection(t)
	if _, err := f.db.Exec("PRAGMA foreign_keys = OFF"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec("DELETE FROM secrets WHERE id IN (?, ?)", f.keySecret.ID, f.csSecret.ID); err != nil {
		t.Fatalf("deleting secrets: %v", err)
	}

	_, err := f.apiKey(t, conn)
	if !errors.Is(err, coresecrets.ErrLinkedSecretMissing) || !strings.Contains(err.Error(), f.keySecret.ID) ||
		!strings.Contains(err.Error(), "openai") {
		t.Fatalf("api key err = %v", err)
	}
	if _, err := f.clientSecret(t, conn.ID); !errors.Is(err, coresecrets.ErrLinkedSecretMissing) ||
		!strings.Contains(err.Error(), f.csSecret.ID) {
		t.Fatalf("client secret err = %v", err)
	}
	if _, err := f.svc.TestConnection(f.ctx, conn.ID); !errors.Is(err, coresecrets.ErrLinkedSecretMissing) {
		t.Fatalf("TestConnection err = %v, want ErrLinkedSecretMissing", err)
	}
	got, err := f.svc.ByID(f.ctx, conn.ID)
	if err != nil || got.APIKeyLink == nil || !got.APIKeyLink.Missing || got.APIKeyLink.SecretID != f.keySecret.ID ||
		got.OAuth.ClientSecretLink == nil || !got.OAuth.ClientSecretLink.Missing {
		t.Fatalf("view = %+v %v, want missing links", got, err)
	}
}

func TestAIProviderDeleteRowRemovesLinkReferences(t *testing.T) {
	f := newLinkFixture(t)
	conn := f.linkedConnection(t)
	for _, id := range []string{f.keySecret.ID, f.csSecret.ID} {
		if err := f.vault.Delete(f.ctx, id, true); !errors.Is(err, coresecrets.ErrLinkedInUse) {
			t.Fatalf("delete while linked = %v, want ErrLinkedInUse", err)
		}
	}
	deleted, err := f.svc.Delete(f.ctx, conn.ID)
	if err != nil || !deleted {
		t.Fatalf("delete connection = %v %v", deleted, err)
	}
	for _, id := range []string{f.keySecret.ID, f.csSecret.ID} {
		if err := f.vault.Delete(f.ctx, id, false); err != nil {
			t.Fatalf("secret %s still blocked: %v", id, err)
		}
	}
}

func TestAIProviderCreateWithBadLinkLeavesNoRow(t *testing.T) {
	f := newLinkFixture(t)
	_, err := f.svc.Create(f.ctx, "user1", CreateAIProviderInput{
		Name: "x", ProviderType: "openai", APIKeySecretID: f.keySecret.ID, AuthMethod: AuthMethodAPIKey,
		OAuth: &AIProviderOAuthInput{ClientID: "cid", ClientSecretSecretID: "nope"},
	})
	if !errors.Is(err, coresecrets.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
	var n int
	if err := f.db.QueryRow("SELECT COUNT(*) FROM ai_provider_connections").Scan(&n); err != nil || n != 0 {
		t.Fatalf("rows = %d %v, want 0", n, err)
	}
	refs, err := f.vault.LinkReferences(f.ctx, f.keySecret.ID)
	if err != nil || len(refs) != 0 {
		t.Fatalf("stray references %v %v", refs, err)
	}
}

func TestAIProviderValueAndSecretTogetherRefused(t *testing.T) {
	f := newLinkFixture(t)
	_, err := f.svc.Create(f.ctx, "user1", CreateAIProviderInput{
		Name: "x", ProviderType: "openai", APIKey: "k", APIKeySecretID: f.keySecret.ID,
	})
	if !errors.Is(err, ErrLinkAndValue) {
		t.Fatalf("create err = %v, want ErrLinkAndValue", err)
	}
	conn := f.linkedConnection(t)
	own := "k"
	_, _, err = f.svc.Update(f.ctx, "user1", conn.ID, UpdateAIProviderInput{
		OAuth: &AIProviderOAuthInput{ClientSecret: own, ClientSecretSecretID: f.csSecret.ID},
	})
	if !errors.Is(err, ErrLinkAndValue) {
		t.Fatalf("update err = %v, want ErrLinkAndValue", err)
	}
}

func TestAIProviderFailedUpdateLeavesTheLinkIntact(t *testing.T) {
	f := newLinkFixture(t)
	conn := f.linkedConnection(t)

	// An own value on a linked field plus a default that must be refused
	// (a disabled default): the refusal comes before anything is written.
	own := "own-key"
	off := false
	on := true
	_, _, err := f.svc.Update(f.ctx, "user1", conn.ID, UpdateAIProviderInput{APIKey: &own, Enabled: &off, IsDefault: &on})
	if !errors.Is(err, ErrInvalidConnection) {
		t.Fatalf("err = %v, want ErrInvalidConnection", err)
	}
	got, err := f.svc.ByID(f.ctx, conn.ID)
	if err != nil || got.APIKeyLink == nil || got.APIKeyLink.SecretID != f.keySecret.ID || !got.Enabled {
		t.Fatalf("the link was lost or the row changed: %+v %v", got, err)
	}
	if v, err := f.apiKey(t, got); err != nil || v != "key-v1" {
		t.Fatalf("api key = %q %v, want key-v1", v, err)
	}

	// A bad auth method is refused the same way.
	bad := "carrier-pigeon"
	if _, _, err := f.svc.Update(f.ctx, "user1", conn.ID, UpdateAIProviderInput{APIKey: &own, AuthMethod: &bad}); err == nil {
		t.Fatal("an invalid auth method was accepted")
	}
	if got, err := f.svc.ByID(f.ctx, conn.ID); err != nil || got.APIKeyLink == nil {
		t.Fatalf("the link was lost after a bad auth method: %+v %v", got, err)
	}
}

func TestAIProviderRefusedSecondLinkChangesNothing(t *testing.T) {
	f := newLinkFixture(t)
	conn := f.linkedConnection(t)
	if _, err := f.db.Exec("INSERT INTO environments (id, name) VALUES ('env1', 'prod')"); err != nil {
		t.Fatal(err)
	}
	envID := "env1"
	envSecret, _, err := f.vault.Create(f.ctx, "user1", envID, coresecrets.CreateRequest{
		Name: "ENV_ONLY", Scope: coresecrets.ScopeEnvironment, EnvironmentID: &envID, Value: "env-v1",
	})
	if err != nil {
		t.Fatal(err)
	}
	newKey, _, err := f.vault.Create(f.ctx, "user1", "", coresecrets.CreateRequest{
		Name: "NEW_KEY", Scope: coresecrets.ScopeGlobal, Value: "new-v1",
	})
	if err != nil {
		t.Fatal(err)
	}

	_, _, err = f.svc.Update(f.ctx, "user1", conn.ID, UpdateAIProviderInput{
		APIKeySecretID: newKey.ID,
		OAuth:          &AIProviderOAuthInput{ClientID: "cid", ClientSecretSecretID: envSecret.ID},
	})
	if !errors.Is(err, coresecrets.ErrLinkScopeDenied) {
		t.Fatalf("err = %v, want ErrLinkScopeDenied", err)
	}
	got, err := f.svc.ByID(f.ctx, conn.ID)
	if err != nil || got.APIKeyLink == nil || got.APIKeyLink.SecretID != f.keySecret.ID ||
		got.OAuth.ClientSecretLink == nil || got.OAuth.ClientSecretLink.SecretID != f.csSecret.ID {
		t.Fatalf("the refused request changed a link: %+v %v", got, err)
	}
	if refs, err := f.vault.LinkReferences(f.ctx, newKey.ID); err != nil || len(refs) != 0 {
		t.Fatalf("the first link was written before the second was refused: %v %v", refs, err)
	}
}

func TestAIProviderCreateRefusedLinkKeepsTheCurrentDefault(t *testing.T) {
	f := newLinkFixture(t)
	first, err := f.svc.Create(f.ctx, "user1", CreateAIProviderInput{Name: "first", ProviderType: "openai", IsDefault: true})
	if err != nil || !first.IsDefault {
		t.Fatalf("seeding the default: %+v %v", first, err)
	}

	_, err = f.svc.Create(f.ctx, "user1", CreateAIProviderInput{
		Name: "second", ProviderType: "openai", IsDefault: true, APIKeySecretID: "nope",
	})
	if !errors.Is(err, coresecrets.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
	got, err := f.svc.Default(f.ctx)
	if err != nil || got == nil || got.ID != first.ID {
		t.Fatalf("default = %+v %v, want the first connection to keep it", got, err)
	}
	var n int
	if err := f.db.QueryRow("SELECT COUNT(*) FROM ai_provider_connections").Scan(&n); err != nil || n != 1 {
		t.Fatalf("rows = %d %v, want 1", n, err)
	}

	second, err := f.svc.Create(f.ctx, "user1", CreateAIProviderInput{
		Name: "second", ProviderType: "openai", IsDefault: true, APIKeySecretID: f.keySecret.ID,
	})
	if err != nil || !second.IsDefault {
		t.Fatalf("a good link did not take the default: %+v %v", second, err)
	}
	if prev, err := f.svc.ByID(f.ctx, first.ID); err != nil || prev.IsDefault {
		t.Fatalf("the old default was not cleared: %+v %v", prev, err)
	}
}

func TestAIProviderLinkChangeIsReportedOnlyWhenSomethingChanged(t *testing.T) {
	f := newLinkFixture(t)
	conn, err := f.svc.Create(f.ctx, "user1", CreateAIProviderInput{Name: "plain", ProviderType: "openai", APIKey: "pw"})
	if err != nil {
		t.Fatal(err)
	}
	own := "new"
	_, changes, err := f.svc.Update(f.ctx, "user1", conn.ID, UpdateAIProviderInput{APIKey: &own, APIKeyUnlink: false})
	if err != nil || changes != (UpdateLinkChanges{}) {
		t.Fatalf("own over own: %+v %v, want nothing reported", changes, err)
	}
	_, changes, err = f.svc.Update(f.ctx, "user1", conn.ID, UpdateAIProviderInput{APIKeyUnlink: true})
	if err != nil || changes != (UpdateLinkChanges{}) {
		t.Fatalf("unlink of an own value: %+v %v, want nothing reported", changes, err)
	}
}

func TestAIProviderLinkErrorStatus(t *testing.T) {
	cases := map[error]struct {
		code   string
		status int
	}{
		coresecrets.ErrLinkScopeDenied:     {string(ErrAIProviderLinkScopeDenied), http.StatusForbidden},
		coresecrets.ErrLinkSystemSecret:    {string(ErrAIProviderLinkInvalid), http.StatusBadRequest},
		coresecrets.ErrNotLinkable:         {string(ErrAIProviderLinkInvalid), http.StatusBadRequest},
		ErrLinkAndValue:                    {string(ErrAIProviderLinkAndValue), http.StatusBadRequest},
		coresecrets.ErrNotFound:            {string(ErrAIProviderSecretNotFound), http.StatusNotFound},
		coresecrets.ErrLinkedSecretMissing: {string(ErrAIProviderLinkedSecretMissing), http.StatusConflict},
	}
	for in, want := range cases {
		code, status, ok := linkErrorStatus(in)
		if !ok || string(code) != want.code || status != want.status {
			t.Errorf("%v -> %q %d %v, want %q %d", in, code, status, ok, want.code, want.status)
		}
	}
	if _, _, ok := linkErrorStatus(errors.New("boom")); ok {
		t.Error("an unrelated error must not map")
	}
}
