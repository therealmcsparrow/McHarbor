// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/plugincaps"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
)

const testCreds = "hvs.TESTTOKEN-not-for-logs"

// fakePlugin is the plugin router: it serves the declared get and test routes and records
// every body it receives, so a test can see what reached the plugin.
type fakePlugin struct {
	mu     sync.Mutex
	gets   []sourceCallBody
	status int
	value  string
	body   string
}

func (p *fakePlugin) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var body sourceCallBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	p.mu.Lock()
	if strings.HasSuffix(r.URL.Path, "/get") {
		p.gets = append(p.gets, body)
	}
	status, value, raw := p.status, p.value, p.body
	p.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	if status != 0 && status != http.StatusOK {
		w.WriteHeader(status)
		if raw == "" {
			raw = `{"success":false,"code":"err.demo"}`
		}
		if _, err := w.Write([]byte(raw)); err != nil {
			panic(err) // panic-ok: a test fake that cannot write its response has no caller to tell
		}
		return
	}
	out, err := json.Marshal(map[string]any{"success": true, "data": map[string]string{"value": value}})
	if err != nil {
		panic(err) // panic-ok: a test fake whose fixed payload does not encode is a broken test
	}
	if _, err := w.Write(out); err != nil {
		panic(err) // panic-ok: a test fake that cannot write its response has no caller to tell
	}
}

func (p *fakePlugin) getCount() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.gets)
}

type fakeAudit struct {
	mu      sync.Mutex
	entries []audit.Entry
}

func (a *fakeAudit) RecordContext(_ context.Context, _, _ string, e audit.Entry) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.entries = append(a.entries, e)
	return nil
}

func (a *fakeAudit) count(action string) int {
	a.mu.Lock()
	defer a.mu.Unlock()
	n := 0
	for _, e := range a.entries {
		if e.Action == action {
			n++
		}
	}
	return n
}

// fakeAuthz grants secrets.use and secrets.view per user and environment ("" is installation-wide).
type fakeAuthz map[string]map[string]bool

func (f fakeAuthz) HasPermission(_ context.Context, userID, envID string, perm rbac.Permission) (bool, error) {
	return (perm == PermSecretsUse || perm == rbac.PermSecretsView) && f[userID][envID], nil
}

func as(ctx context.Context, userID string) context.Context {
	return context.WithValue(ctx, auth.UserContextKey, &auth.User{ID: userID, Username: userID})
}

type sourceFixture struct {
	db      *sql.DB
	vault   *coresecrets.Service
	store   *SourceStore
	fetcher *SourceFetcher
	plugin  *fakePlugin
	audit   *fakeAudit
	credsID string
	clock   time.Time
}

func newSourceFixture(t *testing.T) *sourceFixture {
	t.Helper()
	dir := t.TempDir()
	database, err := db.OpenSQLite(filepath.Join(dir, "sources.db"))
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
	vault := coresecrets.NewService(database, enc, allowAll{})
	creds, _, err := vault.Create(t.Context(), "", "", coresecrets.CreateRequest{
		Name: "BAO_TOKEN", Scope: coresecrets.ScopeGlobal, Value: testCreds,
	})
	if err != nil {
		t.Fatalf("creating the credentials secret: %v", err)
	}
	f := &sourceFixture{db: database, vault: vault, plugin: &fakePlugin{value: "db-password"}, audit: &fakeAudit{},
		credsID: creds.ID, clock: time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)}
	f.store = NewSourceStore(database, vault)
	decl := func(pt string) (plugincaps.Capability, bool) {
		if pt != "demo_vault" {
			return plugincaps.Capability{}, false
		}
		return plugincaps.Capability{Plugin: "demo-source", Kind: plugincaps.KindSecretSource, ProviderType: pt,
			Routes: map[string]string{"get": "/api/demo-source/get", "test": "/api/demo-source/test"}}, true
	}
	authz := fakeAuthz{"alice": {"": true, "env-a": true}, "carol": {"env-a": true}}
	f.fetcher = NewSourceFetcher(FetcherDeps{Store: f.store, Vault: vault, Seal: enc, Authz: authz, Plugins: f.plugin,
		Decl: decl, Audit: f.audit, Prints: vault})
	f.fetcher.now = func() time.Time { return f.clock }
	return f
}

func (f *sourceFixture) addSource(t *testing.T, name, mode string, ttl int) *SecretSource {
	t.Helper()
	src, err := f.store.Create(t.Context(), "admin", SourceRequest{Name: name, ProviderType: "demo_vault",
		Config: map[string]string{"address": "https://bao.test", "mount": "kv"}, CredentialsSecretID: f.credsID,
		Mode: mode, CacheTTLSeconds: ttl})
	if err != nil {
		t.Fatalf("creating source: %v", err)
	}
	return src
}

var stackA = coresecrets.ExternalResource{Type: "stack", ID: "stack-a", EnvironmentID: "env-a"}

func scopeOf(res coresecrets.ExternalResource) coresecrets.ResolveScope {
	return coresecrets.ResolveScope{EnvironmentID: res.EnvironmentID, ResourceType: res.Type, ResourceID: res.ID}
}

func parse(t *testing.T, raw string) coresecrets.ExternalRef {
	t.Helper()
	ref, ok := coresecrets.ParseExternalRef(raw)
	if !ok {
		t.Fatalf("%s did not parse", raw)
	}
	return ref
}

// approve approves raw for res as alice, who holds secrets.use everywhere.
func (f *sourceFixture) approve(t *testing.T, raw string, res coresecrets.ExternalResource) {
	t.Helper()
	if err := f.fetcher.ApproveExternal(as(t.Context(), "alice"), parse(t, raw), res); err != nil {
		t.Fatalf("approving %s: %v", raw, err)
	}
}

// fetch resolves raw for res in a background run: no person in the context.
func (f *sourceFixture) fetch(t *testing.T, raw string, res coresecrets.ExternalResource) (string, error) {
	t.Helper()
	return f.fetcher.FetchExternal(t.Context(), parse(t, raw), scopeOf(res))
}

func (f *sourceFixture) count(t *testing.T, query string) int {
	t.Helper()
	var n int
	if err := f.db.QueryRowContext(t.Context(), query).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func reasonOf(err error) string {
	var ext *coresecrets.ExternalError
	if errors.As(err, &ext) {
		return ext.Reason
	}
	return ""
}

// TestSavingWithoutSecretsUseIsRefused: someone without secrets.use on the source cannot approve
// a reference, so the save that calls ApproveExternalReferences is refused and nothing is recorded.
func TestSavingWithoutSecretsUseIsRefused(t *testing.T) {
	f := newSourceFixture(t)
	f.addSource(t, "bao", "", 0)
	reg := coresecrets.NewCallerRegistry()
	if err := reg.Register(f.fetcher); err != nil {
		t.Fatal(err)
	}
	svc := coresecrets.NewServiceWithCallers(f.db, nil, allowAll{}, reg)
	err := svc.ApproveExternalReferences(as(t.Context(), "mallory"), stackA, "postgres://${secret:ext://bao/app/db#password}@db")
	if reasonOf(err) != coresecrets.ReasonDenied || !strings.Contains(err.Error(), "ext://bao/app/db#password") {
		t.Fatalf("a save by someone without secrets.use: %v", err)
	}
	if err := svc.ApproveExternalReferences(t.Context(), stackA, "${secret:ext://bao/app/db#password}"); reasonOf(err) != coresecrets.ReasonDenied {
		t.Fatalf("a save with nobody behind it: %v", err)
	}
	if n := f.count(t, `SELECT COUNT(*) FROM secret_source_approvals`); n != 0 {
		t.Fatalf("%d approvals recorded for refused saves", n)
	}
	if err := svc.ApproveExternalReferences(as(t.Context(), "alice"), stackA, "${secret:ext://bao/app/db#password}"); err != nil {
		t.Fatalf("a save by someone holding secrets.use: %v", err)
	}
	if err := svc.ApproveExternalReferences(as(t.Context(), "mallory"), stackA, "${secret:ext://bao/app/db#password}"); err != nil {
		t.Fatalf("re-saving an approved reference must stay possible: %v", err)
	}
}

// TestApprovedReferenceResolvesInABackgroundRun: approved at save, then resolved end to end by a
// deploy with nobody in the context.
func TestApprovedReferenceResolvesInABackgroundRun(t *testing.T) {
	f := newSourceFixture(t)
	f.addSource(t, "bao", SourceModeLive, 0)
	reg := coresecrets.NewCallerRegistry()
	if err := reg.Register(f.fetcher); err != nil {
		t.Fatal(err)
	}
	svc := coresecrets.NewServiceWithCallers(f.db, nil, allowAll{}, reg)
	value := "postgres://app:${secret:ext://bao/app#pw}@db"
	if err := svc.ApproveExternalReferences(as(t.Context(), "alice"), stackA, value); err != nil {
		t.Fatal(err)
	}
	got, err := svc.ResolveValue(t.Context(), value, scopeOf(stackA), "DSN")
	if err != nil || got != "postgres://app:db-password@db" {
		t.Fatalf("background resolve = %q, %v", got, err)
	}
}

// TestUnapprovedReferenceIsRefusedAtResolve: a reference written straight into storage, or one
// approved for another resource, never reaches the plugin, whoever runs the deploy.
func TestUnapprovedReferenceIsRefusedAtResolve(t *testing.T) {
	f := newSourceFixture(t)
	f.addSource(t, "bao", SourceModeLive, 0)
	f.approve(t, "ext://bao/app#pw", stackA)

	stackB := coresecrets.ExternalResource{Type: "stack", ID: "stack-b", EnvironmentID: "env-a"}
	for _, ctx := range []context.Context{t.Context(), as(t.Context(), "alice")} {
		_, err := f.fetcher.FetchExternal(ctx, parse(t, "ext://bao/app#pw"), scopeOf(stackB))
		if reasonOf(err) != coresecrets.ReasonNotApproved || !strings.Contains(err.Error(), "ext://bao/app#pw") {
			t.Fatalf("a reference approved for another resource: %v", err)
		}
		_, err = f.fetcher.FetchExternal(ctx, parse(t, "ext://bao/other#pw"), scopeOf(stackA))
		if reasonOf(err) != coresecrets.ReasonNotApproved {
			t.Fatalf("an injected reference: %v", err)
		}
	}
	if _, err := f.fetcher.FetchExternal(t.Context(), parse(t, "ext://bao/app#pw"), coresecrets.ResolveScope{}); reasonOf(err) != coresecrets.ReasonNotApproved {
		t.Fatalf("a scope with no resource: %v", err)
	}
	if got := f.plugin.getCount(); got != 0 {
		t.Fatalf("refused references reached the plugin %d times", got)
	}
	if f.audit.count("secret_source.refused") == 0 {
		t.Fatal("refusals were not audited")
	}
}

// TestSecretsUseIsCheckedWhereTheSourceLives: an environment source needs secrets.use in that
// environment, and refuses resources of another environment altogether.
func TestSecretsUseIsCheckedWhereTheSourceLives(t *testing.T) {
	f := newSourceFixture(t)
	if _, err := f.store.Create(t.Context(), "admin", SourceRequest{Name: "bao-a", ProviderType: "demo_vault",
		EnvironmentID: "env-a", CredentialsSecretID: f.credsID}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.store.Create(t.Context(), "admin", SourceRequest{Name: "global", ProviderType: "demo_vault",
		CredentialsSecretID: f.credsID}); err != nil {
		t.Fatal(err)
	}
	if err := f.fetcher.ApproveExternal(as(t.Context(), "carol"), parse(t, "ext://bao-a/x"), stackA); err != nil {
		t.Fatalf("carol holds secrets.use in env-a: %v", err)
	}
	if err := f.fetcher.ApproveExternal(as(t.Context(), "carol"), parse(t, "ext://global/x"), stackA); reasonOf(err) != coresecrets.ReasonDenied {
		t.Fatalf("a global source needs installation-wide secrets.use: %v", err)
	}
	other := coresecrets.ExternalResource{Type: "stack", ID: "stack-z", EnvironmentID: "env-z"}
	if err := f.fetcher.ApproveExternal(as(t.Context(), "alice"), parse(t, "ext://bao-a/x"), other); reasonOf(err) != coresecrets.ReasonDenied {
		t.Fatalf("an env-a source referenced from env-z: %v", err)
	}
}

// TestCopyModeStoresSealedOutsideTheVault: the default mode fetches once, keeps the value sealed
// in the source's own copy table (never a vault secret a `${secret:NAME}` could name), serves
// later resolutions from it, audits the fetch, and a sync replaces it.
func TestCopyModeStoresSealedOutsideTheVault(t *testing.T) {
	f := newSourceFixture(t)
	f.addSource(t, "bao", "", 0)
	f.approve(t, "ext://bao/app/db#password", stackA)

	for range 3 {
		v, err := f.fetch(t, "ext://bao/app/db#password", stackA)
		if err != nil || v != "db-password" {
			t.Fatalf("fetch = %q, %v", v, err)
		}
	}
	if got := f.plugin.getCount(); got != 1 {
		t.Errorf("copy mode reached the plugin %d times, want 1", got)
	}
	if n := f.count(t, `SELECT COUNT(*) FROM secrets WHERE name LIKE 'EXT_%' OR group_name = 'external'`); n != 0 {
		t.Errorf("copy mode wrote %d vault secrets", n)
	}
	var sealed string
	if err := f.db.QueryRowContext(t.Context(), `SELECT value FROM secret_source_copies`).Scan(&sealed); err != nil {
		t.Fatal(err)
	}
	if sealed == "" || strings.Contains(sealed, "db-password") {
		t.Errorf("the copy is not sealed: %q", sealed)
	}
	if got := f.audit.count("secret_source.copy"); got != 1 {
		t.Errorf("copy fetches audited %d times, want 1", got)
	}
	gets := f.plugin.gets
	if gets[0].Credentials != testCreds || gets[0].Path != "app/db" || gets[0].Field != "password" || gets[0].Config["mount"] != "kv" {
		t.Errorf("the plugin received %+v", gets[0])
	}

	f.plugin.value = "rotated"
	if err := f.fetcher.Sync(t.Context(), "ext://bao/app/db#password"); err != nil {
		t.Fatalf("sync: %v", err)
	}
	if v, err := f.fetch(t, "ext://bao/app/db#password", stackA); err != nil || v != "rotated" {
		t.Errorf("after a sync the copy holds %q, %v", v, err)
	}
	if got := f.audit.count("secret_source.sync"); got != 1 {
		t.Errorf("sync audited %d times, want 1", got)
	}
}

// TestConcurrentFirstCopiesBothSucceed: two deploys making the first copy at once both resolve.
func TestConcurrentFirstCopiesBothSucceed(t *testing.T) {
	f := newSourceFixture(t)
	f.addSource(t, "bao", "", 0)
	f.approve(t, "ext://bao/app#pw", stackA)
	var wg sync.WaitGroup
	errs := make([]error, 4)
	for i := range errs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, errs[i] = f.fetch(t, "ext://bao/app#pw", stackA)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Errorf("deploy %d: %v", i, err)
		}
	}
	if n := f.count(t, `SELECT COUNT(*) FROM secret_source_copies`); n != 1 {
		t.Errorf("%d copies, want 1", n)
	}
}

// TestCacheModeRespectsTTL proves a cached value is served until its TTL passes and refetched after.
func TestCacheModeRespectsTTL(t *testing.T) {
	f := newSourceFixture(t)
	f.addSource(t, "bao", SourceModeCache, 60)
	f.approve(t, "ext://bao/app", stackA)

	for range 2 {
		if _, err := f.fetch(t, "ext://bao/app", stackA); err != nil {
			t.Fatal(err)
		}
	}
	if got := f.plugin.getCount(); got != 1 {
		t.Fatalf("within the TTL the plugin was reached %d times, want 1", got)
	}
	f.clock = f.clock.Add(59 * time.Second)
	if _, err := f.fetch(t, "ext://bao/app", stackA); err != nil {
		t.Fatal(err)
	}
	if got := f.plugin.getCount(); got != 1 {
		t.Fatalf("one second before expiry the plugin was reached %d times, want 1", got)
	}
	f.clock = f.clock.Add(2 * time.Second)
	if _, err := f.fetch(t, "ext://bao/app", stackA); err != nil {
		t.Fatal(err)
	}
	if got := f.plugin.getCount(); got != 2 {
		t.Errorf("after the TTL the plugin was reached %d times, want 2", got)
	}
	if n := f.count(t, `SELECT COUNT(*) FROM secret_source_copies`); n != 0 {
		t.Errorf("cache mode stored %d copies", n)
	}
	if got := f.audit.count("secret_source.fetch"); got != 2 {
		t.Errorf("fetches audited %d times, want 2", got)
	}
}

// TestLiveModeNeverStores proves fetch-every-time reaches the plugin on every resolution and leaves
// nothing behind.
func TestLiveModeNeverStores(t *testing.T) {
	f := newSourceFixture(t)
	f.addSource(t, "bao", SourceModeLive, 0)
	f.approve(t, "ext://bao/app#pw", stackA)
	for range 3 {
		if _, err := f.fetch(t, "ext://bao/app#pw", stackA); err != nil {
			t.Fatal(err)
		}
	}
	if got := f.plugin.getCount(); got != 3 {
		t.Errorf("live mode reached the plugin %d times, want 3", got)
	}
	if n := f.count(t, `SELECT COUNT(*) FROM secret_source_copies`); n != 0 {
		t.Errorf("live mode stored %d copies", n)
	}
	if got := f.audit.count("secret_source.fetch"); got != 3 {
		t.Errorf("fetches audited %d times, want 3", got)
	}
	if err := f.fetcher.Sync(t.Context(), "ext://bao/app#pw"); !errors.Is(err, ErrSourceNotCopy) {
		t.Errorf("syncing a live source: %v", err)
	}
}

// TestFetchFailuresAreScrubbed proves a plugin's error body never reaches the returned error or the
// audit entry, and each failure keeps the reference and a fixed reason.
func TestFetchFailuresAreScrubbed(t *testing.T) {
	cases := []struct {
		status int
		reason string
	}{
		{http.StatusNotFound, coresecrets.ReasonNotFound},
		{http.StatusForbidden, coresecrets.ReasonDenied},
		{http.StatusInternalServerError, coresecrets.ReasonFailed},
	}
	for _, tc := range cases {
		t.Run(tc.reason, func(t *testing.T) {
			f := newSourceFixture(t)
			f.addSource(t, "bao", SourceModeLive, 0)
			f.approve(t, "ext://bao/app#pw", stackA)
			f.plugin.status = tc.status
			f.plugin.body = `{"success":false,"code":"err.demo","detail":"token ` + testCreds + ` rejected"}`
			_, err := f.fetch(t, "ext://bao/app#pw", stackA)
			var ext *coresecrets.ExternalError
			if !errors.As(err, &ext) || ext.Reason != tc.reason || ext.Ref != "ext://bao/app#pw" {
				t.Fatalf("got %v, want reason %s naming the reference", err, tc.reason)
			}
			if strings.Contains(err.Error(), testCreds) {
				t.Errorf("credentials leaked into the error: %v", err)
			}
			for _, e := range f.audit.entries {
				if strings.Contains(e.Details, testCreds) || strings.Contains(e.Details, "db-password") {
					t.Errorf("the audit entry carries a secret: %s", e.Details)
				}
			}
			if f.audit.count("secret_source.fetch") != 1 {
				t.Error("a failed fetch was not audited")
			}
		})
	}
}

// slowPlugin ignores its context and answers late, like a hung provider.
type slowPlugin struct{ delay time.Duration }

func (p slowPlugin) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	time.Sleep(p.delay)
	w.WriteHeader(http.StatusOK)
}

// TestTestAndSyncAreBounded: a plugin that ignores its context cannot hold a test or a sync past
// the fetch bound.
func TestTestAndSyncAreBounded(t *testing.T) {
	f := newSourceFixture(t)
	src := f.addSource(t, "bao", "", 0)
	f.fetcher.plugins = slowPlugin{delay: 400 * time.Millisecond}
	f.fetcher.timeout = 30 * time.Millisecond
	start := time.Now()
	if reason := f.fetcher.Test(t.Context(), src); reason != coresecrets.ReasonTimeout {
		t.Fatalf("test reason %q, want timeout", reason)
	}
	if err := f.fetcher.Sync(t.Context(), "ext://bao/app#pw"); reasonOf(err) != coresecrets.ReasonTimeout {
		t.Fatalf("sync: %v", err)
	}
	if elapsed := time.Since(start); elapsed > 300*time.Millisecond {
		t.Fatalf("the bound did not hold: %v", elapsed)
	}
}

// TestUnknownSourceAndProvider proves a reference to a missing source, or to a source whose
// provider no plugin serves, fails with its own reason rather than an empty value.
func TestUnknownSourceAndProvider(t *testing.T) {
	f := newSourceFixture(t)
	if _, err := f.fetch(t, "ext://nowhere/app", stackA); reasonOf(err) != coresecrets.ReasonSourceNotFound {
		t.Errorf("missing source: %v", err)
	}
	if _, err := f.store.Create(t.Context(), "admin", SourceRequest{Name: "other", ProviderType: "unknown_kind",
		CredentialsSecretID: f.credsID, Mode: SourceModeLive}); err != nil {
		t.Fatal(err)
	}
	f.approve(t, "ext://other/app", stackA)
	if _, err := f.fetch(t, "ext://other/app", stackA); reasonOf(err) != coresecrets.ReasonUnavailable {
		t.Errorf("unserved provider: %v", err)
	}
}

// TestSourceCredentialsOnlyThroughTheVault proves a source cannot carry a login as a setting and
// cannot be saved without naming a real vault secret.
func TestSourceCredentialsOnlyThroughTheVault(t *testing.T) {
	f := newSourceFixture(t)
	ctx := t.Context()
	for _, key := range []string{"token", "vault_token", "password", "secret_id", "client_secret", "api_key", "private_key"} {
		_, err := f.store.Create(ctx, "admin", SourceRequest{Name: "bao", ProviderType: "demo_vault",
			Config: map[string]string{key: "s3cr3t"}, CredentialsSecretID: f.credsID})
		if !errors.Is(err, ErrSourceCredentialsInline) {
			t.Errorf("config key %q: got %v, want ErrSourceCredentialsInline", key, err)
		}
	}
	for _, id := range []string{"", "d0000000000000000000"} {
		_, err := f.store.Create(ctx, "admin", SourceRequest{Name: "bao", ProviderType: "demo_vault", CredentialsSecretID: id})
		if !errors.Is(err, ErrSourceCredentialsMissing) {
			t.Errorf("credentials %q: got %v, want ErrSourceCredentialsMissing", id, err)
		}
	}
	if n := f.count(t, `SELECT COUNT(*) FROM secret_sources`); n != 0 {
		t.Errorf("%d refused sources were stored", n)
	}
}

// TestSourceValidation pins the rest of the request rules: names, modes and cache bounds.
func TestSourceValidation(t *testing.T) {
	f := newSourceFixture(t)
	bad := []SourceRequest{
		{Name: "Bad Name", ProviderType: "demo_vault"},
		{Name: "d4kq2ub3n5r1s0g8h7a6", ProviderType: "demo_vault"},
		{Name: "bao", ProviderType: "Demo"},
		{Name: "bao", ProviderType: "demo_vault", Mode: "forever"},
		{Name: "bao", ProviderType: "demo_vault", Mode: SourceModeCache, CacheTTLSeconds: 5},
		{Name: "bao", ProviderType: "demo_vault", Mode: SourceModeCache, CacheTTLSeconds: maxCacheTTL + 1},
	}
	for _, req := range bad {
		req.CredentialsSecretID = f.credsID
		if _, err := f.store.Create(t.Context(), "admin", req); !errors.Is(err, ErrSourceInvalid) {
			t.Errorf("%+v: got %v, want ErrSourceInvalid", req, err)
		}
	}
	src := f.addSource(t, "bao", "", 0)
	if src.Mode != SourceModeCopy {
		t.Errorf("default mode = %q, want copy", src.Mode)
	}
	if _, err := f.store.Create(t.Context(), "admin", SourceRequest{Name: "bao", ProviderType: "demo_vault",
		CredentialsSecretID: f.credsID}); !errors.Is(err, ErrSourceDuplicate) {
		t.Errorf("duplicate name: %v", err)
	}
}

func TestSourceUsageCountsCopiesAndApprovalsPerSource(t *testing.T) {
	f := newSourceFixture(t)
	a := f.addSource(t, "bao-a", SourceModeCopy, 0)
	b := f.addSource(t, "bao-b", SourceModeCopy, 0)
	if err := f.store.PutCopy(t.Context(), a.ID, "kv/db", "sealed1"); err != nil {
		t.Fatal(err)
	}
	if err := f.store.PutCopy(t.Context(), a.ID, "kv/api", "sealed2"); err != nil {
		t.Fatal(err)
	}
	f.approve(t, "ext://bao-b/kv/db", stackA)
	usage, err := f.store.Usage(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if usage[a.ID].Copies != 2 || usage[a.ID].LastSyncedAt == "" || usage[a.ID].Approvals != 0 {
		t.Fatalf("a = %+v", usage[a.ID])
	}
	if usage[b.ID].Copies != 0 || usage[b.ID].Approvals != 1 {
		t.Fatalf("b = %+v", usage[b.ID])
	}
}
