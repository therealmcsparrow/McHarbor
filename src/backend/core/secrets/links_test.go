// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

// useAuthorizer grants secrets.manage_global (so fixtures can be created) and
// secrets.use only on the environments listed, "" being the global grant. It
// records every secrets.use question so a test can see which scope was asked.
type useAuthorizer struct {
	mu      sync.Mutex
	allowed map[string]bool
	asked   []string
}

func (a *useAuthorizer) HasPermission(_ context.Context, _, envID string, perm rbac.Permission) (bool, error) {
	if perm != permSecretsUse {
		return true, nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.asked = append(a.asked, envID)
	return a.allowed[envID], nil
}

func seedRegistry(t *testing.T, svc *Service, database *sql.DB, id, name, password string) {
	t.Helper()
	ciphertext := ""
	if password != "" {
		var err error
		ciphertext, err = svc.enc.Encrypt(password)
		if err != nil {
			t.Fatalf("encrypting fixture: %v", err)
		}
	}
	if _, err := database.Exec(
		"INSERT INTO registries (id, name, url, password) VALUES (?, ?, 'https://reg.test', ?)",
		id, name, ciphertext,
	); err != nil {
		t.Fatalf("seeding registry: %v", err)
	}
}

func seedEnvironment(t *testing.T, database *sql.DB, id, name string) {
	t.Helper()
	if _, err := database.Exec("INSERT INTO environments (id, name) VALUES (?, ?)", id, name); err != nil {
		t.Fatalf("seeding environment %s: %v", id, err)
	}
}

func createSecret(t *testing.T, svc *Service, name, scope, envID, value string) *Secret {
	t.Helper()
	req := CreateRequest{Name: name, Scope: scope, Value: value}
	if envID != "" {
		env := envID
		req.EnvironmentID = &env
	}
	sec, _, err := svc.Create(context.Background(), "user1", envID, req)
	if err != nil {
		t.Fatalf("creating secret %s: %v", name, err)
	}
	return sec
}

func registryTarget(id string) LinkTarget {
	return LinkTarget{Table: "registries", RowID: id, Field: "password", RowName: "reg " + id}
}

func envTarget(envID, field string) LinkTarget {
	return LinkTarget{Table: "environments", RowID: envID, Field: field, RowName: "env " + envID, EnvironmentID: envID}
}

// withEnvironmentsLinkable swaps linkCatalog for one that marks the
// environments entries Linkable, so the environment scope rule stays under test
// while production keeps them off.
func withEnvironmentsLinkable(t *testing.T) {
	t.Helper()
	previous := linkCatalog
	linkCatalog = func() []LegacyColumn {
		catalog := LegacyCatalog()
		for i := range catalog {
			if catalog[i].Table == "environments" && catalog[i].EnvScoped {
				catalog[i].Linkable = true
			}
		}
		return catalog
	}
	t.Cleanup(func() { linkCatalog = previous })
}

func registryState(t *testing.T, database *sql.DB, id string) (sql.NullString, sql.NullString) {
	t.Helper()
	var pointer, legacy sql.NullString
	if err := database.QueryRow(
		"SELECT password_secret_id, password FROM registries WHERE id = ?", id,
	).Scan(&pointer, &legacy); err != nil {
		t.Fatalf("reading registry: %v", err)
	}
	return pointer, legacy
}

func envPointer(t *testing.T, database *sql.DB, envID, column string) sql.NullString {
	t.Helper()
	var pointer sql.NullString
	if err := database.QueryRow( // SQL identifier: test passes a fixed catalogue column name
		"SELECT "+column+" FROM environments WHERE id = ?", envID,
	).Scan(&pointer); err != nil {
		t.Fatalf("reading environment pointer: %v", err)
	}
	return pointer
}

func referenceCount(t *testing.T, database *sql.DB, where string, args ...any) int {
	t.Helper()
	var n int
	if err := database.QueryRow( // SQL identifier: test-only fixed predicates
		"SELECT COUNT(*) FROM secret_references WHERE "+where, args...,
	).Scan(&n); err != nil {
		t.Fatalf("counting references: %v", err)
	}
	return n
}

func TestLinkGlobalRowRefusesEnvSecret(t *testing.T) {
	svc, database := newTestService(t, fakeAuthorizer{global: true})
	ctx := context.Background()
	seedRegistry(t, svc, database, "reg1", "ghcr", "own_pw")
	envSecret := createSecret(t, svc, "ENV_PW", ScopeEnvironment, "envAAA", "env_value")

	err := svc.Link(ctx, "user1", registryTarget("reg1"), envSecret.ID)
	if !errors.Is(err, ErrLinkScopeDenied) {
		t.Fatalf("a row with no environment linked an environment secret: err = %v", err)
	}
	pointer, legacy := registryState(t, database, "reg1")
	if pointer.Valid && pointer.String != "" {
		t.Errorf("pointer written on a refused link: %q", pointer.String)
	}
	if legacy.String == "" {
		t.Error("legacy value cleared on a refused link")
	}
	if n := referenceCount(t, database, "secret_id = ?", envSecret.ID); n != 0 {
		t.Errorf("refused link wrote %d reference rows", n)
	}
}

func TestLinkEnvRowAcceptsOwnEnvAndGlobal(t *testing.T) {
	withEnvironmentsLinkable(t)
	svc, database := newTestService(t, fakeAuthorizer{global: true})
	ctx := context.Background()
	own := createSecret(t, svc, "ENV_CA", ScopeEnvironment, "envAAA", "ca_env")
	global := createSecret(t, svc, "GLOBAL_CA", ScopeGlobal, "", "ca_global")

	target := envTarget("envAAA", "tls_ca")
	if err := svc.Link(ctx, "user1", target, own.ID); err != nil {
		t.Fatalf("linking the environment's own secret: %v", err)
	}
	if got := envPointer(t, database, "envAAA", "tls_ca_secret_id"); got.String != own.ID {
		t.Fatalf("pointer = %q, want %q", got.String, own.ID)
	}

	if err := svc.Link(ctx, "user1", target, global.ID); err != nil {
		t.Fatalf("linking a global secret: %v", err)
	}
	if got := envPointer(t, database, "envAAA", "tls_ca_secret_id"); got.String != global.ID {
		t.Fatalf("pointer = %q, want %q", got.String, global.ID)
	}
	// Replacing a link moves the one reference row, it does not add a second.
	if n := referenceCount(t, database, "resource_type = 'link:environments' AND resource_id = 'envAAA'"); n != 1 {
		t.Errorf("expected exactly one link reference after relinking, got %d", n)
	}
	if n := referenceCount(t, database, "secret_id = ?", own.ID); n != 0 {
		t.Errorf("the replaced secret kept %d reference rows", n)
	}
}

// TestLinkRefusesOtherEnvSecret is Review Focus 3: a grant on env A must not let
// an env-B secret be linked into env A, and nothing may be written.
func TestLinkRefusesOtherEnvSecret(t *testing.T) {
	withEnvironmentsLinkable(t)
	svc, database := newTestService(t, fakeAuthorizer{global: true})
	ctx := context.Background()
	seedEnvironment(t, database, "envBBB", "Other Env")
	other := createSecret(t, svc, "OTHER_KEY", ScopeEnvironment, "envBBB", "b_value")

	err := svc.Link(ctx, "user1", envTarget("envAAA", "ssh_key"), other.ID)
	if !errors.Is(err, ErrLinkScopeDenied) {
		t.Fatalf("an env-B secret was linked into env A: err = %v", err)
	}
	if got := envPointer(t, database, "envAAA", "ssh_key_secret_id"); got.Valid && got.String != "" {
		t.Errorf("pointer written on a refused link: %q", got.String)
	}
	if n := referenceCount(t, database, "secret_id = ?", other.ID); n != 0 {
		t.Errorf("refused link wrote %d reference rows", n)
	}
}

func TestLinkRefusesSystemSecret(t *testing.T) {
	svc, database := newTestService(t, fakeAuthorizer{global: true})
	ctx := context.Background()
	seedRegistry(t, svc, database, "reg1", "ghcr", "own_pw")
	seedRegistry(t, svc, database, "reg2", "quay", "other_pw")
	if err := svc.AdoptLegacyColumns(ctx, LegacyCatalog()[1]); err != nil {
		t.Fatalf("adopting registries: %v", err)
	}
	systemID, _ := registryState(t, database, "reg1")

	err := svc.Link(ctx, "user1", registryTarget("reg2"), systemID.String)
	if !errors.Is(err, ErrLinkSystemSecret) {
		t.Fatalf("a system secret was linked: err = %v", err)
	}
}

func TestLinkRequiresSecretsUseAtSecretScope(t *testing.T) {
	withEnvironmentsLinkable(t)
	t.Run("environment grant does not reach a global secret", func(t *testing.T) {
		authz := &useAuthorizer{allowed: map[string]bool{"envAAA": true}}
		svc, database := newTestService(t, authz)
		global := createSecret(t, svc, "GLOBAL_KEY", ScopeGlobal, "", "g")
		own := createSecret(t, svc, "ENV_KEY", ScopeEnvironment, "envAAA", "e")
		ctx := context.Background()

		if err := svc.Link(ctx, "user1", envTarget("envAAA", "tls_key"), global.ID); !errors.Is(err, ErrLinkScopeDenied) {
			t.Fatalf("global secret linked without the global secrets.use grant: err = %v", err)
		}
		if got := envPointer(t, database, "envAAA", "tls_key_secret_id"); got.Valid && got.String != "" {
			t.Errorf("pointer written on a denied link: %q", got.String)
		}
		if err := svc.Link(ctx, "user1", envTarget("envAAA", "tls_key"), own.ID); err != nil {
			t.Fatalf("environment secret with an environment grant: %v", err)
		}
		if len(authz.asked) != 2 || authz.asked[0] != "" || authz.asked[1] != "envAAA" {
			t.Errorf("secrets.use asked at %q, want [\"\" \"envAAA\"]", authz.asked)
		}
	})

	t.Run("global grant does not reach an environment secret", func(t *testing.T) {
		authz := &useAuthorizer{allowed: map[string]bool{"": true}}
		svc, _ := newTestService(t, authz)
		own := createSecret(t, svc, "ENV_KEY", ScopeEnvironment, "envAAA", "e")
		global := createSecret(t, svc, "GLOBAL_KEY", ScopeGlobal, "", "g")
		ctx := context.Background()

		if err := svc.Link(ctx, "user1", envTarget("envAAA", "tls_key"), own.ID); !errors.Is(err, ErrLinkScopeDenied) {
			t.Fatalf("environment secret linked without the grant on its environment: err = %v", err)
		}
		if err := svc.Link(ctx, "user1", envTarget("envAAA", "tls_key"), global.ID); err != nil {
			t.Fatalf("global secret with a global grant: %v", err)
		}
	})

	t.Run("no authorizer denies", func(t *testing.T) {
		svc, _ := newTestService(t, fakeAuthorizer{global: true})
		global := createSecret(t, svc, "GLOBAL_KEY", ScopeGlobal, "", "g")
		svc.auth = nil
		ctx := context.Background()
		if err := svc.Link(ctx, "user1", registryTarget("nope"), global.ID); !errors.Is(err, ErrLinkScopeDenied) {
			t.Fatalf("link with no authorizer: err = %v", err)
		}
	})
}

func TestLinkClearsLegacyAndWritesOneReference(t *testing.T) {
	svc, database := newTestService(t, fakeAuthorizer{global: true})
	ctx := context.Background()
	seedRegistry(t, svc, database, "reg1", "ghcr", "own_pw")
	global := createSecret(t, svc, "REGISTRY_GHCR", ScopeGlobal, "", "vault_pw")

	for i := 0; i < 2; i++ {
		if err := svc.Link(ctx, "user1", registryTarget("reg1"), global.ID); err != nil {
			t.Fatalf("link %d: %v", i, err)
		}
	}
	pointer, legacy := registryState(t, database, "reg1")
	if pointer.String != global.ID {
		t.Errorf("pointer = %q, want %q", pointer.String, global.ID)
	}
	if legacy.String != "" {
		t.Errorf("legacy column not cleared: %q", legacy.String)
	}

	refs, err := svc.References(ctx, global.ID)
	if err != nil {
		t.Fatalf("listing references: %v", err)
	}
	if len(refs) != 1 {
		t.Fatalf("expected one reference row, got %d", len(refs))
	}
	ref := refs[0]
	if ref.ResourceType != "link:registries" || ref.ResourceID != "reg1" {
		t.Errorf("reference = %s/%s", ref.ResourceType, ref.ResourceID)
	}
	if ref.Field == nil || *ref.Field != "password" {
		t.Errorf("reference field = %v, want password", ref.Field)
	}
	// The row's current name, not the RowName the link recorded ("reg reg1").
	if ref.ResourceName == nil || *ref.ResourceName != "ghcr" {
		t.Errorf("reference name = %v", ref.ResourceName)
	}

	info, err := svc.LinkOf(ctx, registryTarget("reg1"))
	if err != nil {
		t.Fatalf("LinkOf: %v", err)
	}
	if info == nil || info.SecretID != global.ID || info.Name != "REGISTRY_GHCR" || info.Version != 1 || info.Scope != ScopeGlobal {
		t.Errorf("LinkOf = %+v", info)
	}
}

func TestLinkOfIsNilForOwnValue(t *testing.T) {
	svc, database := newTestService(t, fakeAuthorizer{global: true})
	ctx := context.Background()
	seedRegistry(t, svc, database, "reg1", "ghcr", "own_pw")
	seedRegistry(t, svc, database, "reg2", "quay", "other_pw")
	if err := svc.AdoptLegacyColumns(ctx, LegacyCatalog()[1]); err != nil {
		t.Fatalf("adopting registries: %v", err)
	}
	if _, err := database.Exec("UPDATE registries SET password_secret_id = NULL WHERE id = 'reg2'"); err != nil {
		t.Fatalf("clearing pointer: %v", err)
	}

	for _, id := range []string{"reg1", "reg2"} {
		info, err := svc.LinkOf(ctx, registryTarget(id))
		if err != nil {
			t.Fatalf("LinkOf(%s): %v", id, err)
		}
		if info != nil {
			t.Errorf("LinkOf(%s) = %+v, want nil for an own value", id, info)
		}
	}
}

// TestReadCredentialFollowsRotation is Review Focus 1: no cached copy, the next
// read after a rotation is the new value.
func TestReadCredentialFollowsRotation(t *testing.T) {
	svc, database := newTestService(t, fakeAuthorizer{global: true})
	ctx := context.Background()
	seedRegistry(t, svc, database, "reg1", "ghcr", "own_pw")
	global := createSecret(t, svc, "REGISTRY_GHCR", ScopeGlobal, "", "first")
	target := registryTarget("reg1")
	if err := svc.Link(ctx, "user1", target, global.ID); err != nil {
		t.Fatalf("link: %v", err)
	}

	read := func() string {
		t.Helper()
		pointer, legacy := registryState(t, database, "reg1")
		got, err := svc.ReadCredential(ctx, target, pointer, legacy.String)
		if err != nil {
			t.Fatalf("ReadCredential: %v", err)
		}
		return got
	}
	if got := read(); got != "first" {
		t.Fatalf("got %q, want first", got)
	}
	if _, _, err := svc.Rotate(ctx, "user1", "", global.ID, RotateRequest{Value: "second"}); err != nil {
		t.Fatalf("rotate: %v", err)
	}
	if got := read(); got != "second" {
		t.Fatalf("after rotation got %q, want second", got)
	}

	var lastUsed sql.NullString
	if err := database.QueryRow("SELECT last_used_at FROM secrets WHERE id = ?", global.ID).Scan(&lastUsed); err != nil {
		t.Fatalf("reading last_used_at: %v", err)
	}
	if !lastUsed.Valid || lastUsed.String == "" {
		t.Error("a linked read did not stamp last_used_at")
	}
}

func TestReadCredentialMissingLinkedIsLoud(t *testing.T) {
	svc, _ := newTestService(t, fakeAuthorizer{global: true})
	ctx := context.Background()

	_, err := svc.ReadCredential(ctx, registryTarget("reg1"),
		sql.NullString{String: "gone-secret-id", Valid: true}, "")
	if !errors.Is(err, ErrLinkedSecretMissing) {
		t.Fatalf("a missing linked secret did not fail loud: err = %v", err)
	}
	msg := err.Error()
	for _, want := range []string{"gone-secret-id", "registries.password", "reg reg1"} {
		if !strings.Contains(msg, want) {
			t.Errorf("error %q does not name %q", msg, want)
		}
	}
}

func TestReadCredentialSystemPointerStillFallsBack(t *testing.T) {
	svc, database := newTestService(t, fakeAuthorizer{global: true})
	ctx := context.Background()
	seedRegistry(t, svc, database, "reg1", "ghcr", "own_pw")
	if err := svc.AdoptLegacyColumns(ctx, LegacyCatalog()[1]); err != nil {
		t.Fatalf("adopting registries: %v", err)
	}
	pointer, legacy := registryState(t, database, "reg1")

	got, err := svc.ReadCredential(ctx, registryTarget("reg1"), pointer, legacy.String)
	if err != nil || got != "own_pw" {
		t.Fatalf("system pointer read = %q, %v", got, err)
	}

	// A dangling pointer beside a legacy value was an own value: today's fallback.
	got, err = svc.ReadCredential(ctx, registryTarget("reg1"),
		sql.NullString{String: "gone-secret-id", Valid: true}, legacy.String)
	if err != nil || got != "own_pw" {
		t.Fatalf("dangling own-value read = %q, %v", got, err)
	}

	got, err = svc.ReadCredential(ctx, registryTarget("reg1"), sql.NullString{}, legacy.String)
	if err != nil || got != "own_pw" {
		t.Fatalf("no-pointer read = %q, %v", got, err)
	}
}

func TestUnlinkRemovesOnlyThatReference(t *testing.T) {
	svc, database := newTestService(t, fakeAuthorizer{global: true})
	ctx := context.Background()
	seedRegistry(t, svc, database, "reg1", "ghcr", "")
	seedRegistry(t, svc, database, "reg2", "quay", "")
	global := createSecret(t, svc, "REGISTRY_SHARED", ScopeGlobal, "", "shared")
	for _, id := range []string{"reg1", "reg2"} {
		if err := svc.Link(ctx, "user1", registryTarget(id), global.ID); err != nil {
			t.Fatalf("link %s: %v", id, err)
		}
	}
	stackField := "DB_PASSWORD"
	if err := svc.TouchReference(ctx, SecretReference{
		SecretID: global.ID, ResourceType: "stack", ResourceID: "wordpress", Field: &stackField,
	}); err != nil {
		t.Fatalf("seeding resolver reference: %v", err)
	}

	if err := svc.Unlink(ctx, registryTarget("reg1")); err != nil {
		t.Fatalf("unlink: %v", err)
	}
	pointer, _ := registryState(t, database, "reg1")
	if pointer.Valid && pointer.String != "" {
		t.Errorf("pointer not cleared: %q", pointer.String)
	}
	if n := referenceCount(t, database, "secret_id = ?", global.ID); n != 2 {
		t.Errorf("expected the other link and the stack reference to survive, got %d rows", n)
	}
	if n := referenceCount(t, database, "resource_id = 'reg1'"); n != 0 {
		t.Errorf("unlinked row kept %d reference rows", n)
	}

	if err := svc.DeleteReference(ctx, global.ID, "stack", "wordpress", stackField); err != nil {
		t.Fatalf("DeleteReference: %v", err)
	}
	if n := referenceCount(t, database, "secret_id = ?", global.ID); n != 1 {
		t.Errorf("DeleteReference removed the wrong rows: %d left, want 1", n)
	}
	if n := referenceCount(t, database, "resource_id = 'reg2'"); n != 1 {
		t.Error("DeleteReference removed the reg2 link reference")
	}
}

func TestUnlinkLeavesOwnValueAlone(t *testing.T) {
	svc, database := newTestService(t, fakeAuthorizer{global: true})
	ctx := context.Background()
	seedRegistry(t, svc, database, "reg1", "ghcr", "own_pw")
	if err := svc.AdoptLegacyColumns(ctx, LegacyCatalog()[1]); err != nil {
		t.Fatalf("adopting registries: %v", err)
	}
	before, _ := registryState(t, database, "reg1")

	if err := svc.Unlink(ctx, registryTarget("reg1")); err != nil {
		t.Fatalf("unlink on an own value: %v", err)
	}
	after, legacy := registryState(t, database, "reg1")
	if after.String != before.String || legacy.String == "" {
		t.Errorf("unlink touched an own value: pointer %q -> %q, legacy %q", before.String, after.String, legacy.String)
	}
}

func TestNotLinkableColumnsRefused(t *testing.T) {
	svc, _ := newTestService(t, fakeAuthorizer{global: true})
	ctx := context.Background()
	global := createSecret(t, svc, "ANY_SECRET", ScopeGlobal, "", "v")

	targets := []LinkTarget{
		{Table: "webhooks", RowID: "wh1", Field: "secret"},
		{Table: "environments", RowID: "envAAA", Field: "agent_token", EnvironmentID: "envAAA"},
		{Table: "settings", RowID: "tls_cert", Field: "value"},
		{Table: "workflows", RowID: "wf1", Field: "variables"},
		{Table: "communication_channels", RowID: "ch1", Field: "config_enc"},
		{Table: "registries", RowID: "reg1", Field: "username"},
	}
	for _, target := range targets {
		name := target.Table + "." + target.Field
		if err := svc.Link(ctx, "user1", target, global.ID); !errors.Is(err, ErrNotLinkable) {
			t.Errorf("Link %s: err = %v, want ErrNotLinkable", name, err)
		}
		if err := svc.Unlink(ctx, target); !errors.Is(err, ErrNotLinkable) {
			t.Errorf("Unlink %s: err = %v, want ErrNotLinkable", name, err)
		}
		if _, err := svc.LinkOf(ctx, target); !errors.Is(err, ErrNotLinkable) {
			t.Errorf("LinkOf %s: err = %v, want ErrNotLinkable", name, err)
		}
	}
}

func TestLinkableCatalogue(t *testing.T) {
	want := map[string]bool{
		"registries.password": false, "git_repos.credential_ref": false, "git_repos.api_token": false,
		"git_repos.ssh_passphrase": false, "storage_locations.password": false,
		"storage_locations.private_key": false, "storage_locations.passphrase": false,
		"storage_locations.ca_certificate": false, "storage_locations.client_certificate": false,
		"storage_locations.client_key": false, "storage_locations.access_key_id": false,
		"storage_locations.secret_access_key": false, "storage_locations.client_secret": false,
		"ai_provider_connections.api_key": false, "ai_provider_connections.oauth_client_secret": false,
		"identity_providers.client_secret": false,
		// The environment TLS columns are linkable and scoped to their environment.
		"environments.tls_ca": true, "environments.tls_cert": true, "environments.tls_key": true,
	}
	seen := 0
	for _, spec := range LegacyCatalog() {
		key := spec.Table + "." + spec.ValueColumn
		_, linkable := want[key]
		if spec.Linkable != linkable {
			t.Errorf("%s Linkable = %v, want %v", key, spec.Linkable, linkable)
		}
		if linkable && spec.EnvScoped != want[key] {
			t.Errorf("%s EnvScoped = %v, want %v", key, spec.EnvScoped, want[key])
		}
		if spec.Linkable {
			seen++
		}
	}
	if seen != len(want) {
		t.Errorf("%d linkable entries, want %d", seen, len(want))
	}
}

// TestEnvironmentTLSIsLinkableAndSSHKeyIsNot: core/docker reads the TLS columns
// through the vault, so they link; no Docker connection uses the SSH key, so a
// link there would point at nothing and is refused.
func TestEnvironmentTLSIsLinkableAndSSHKeyIsNot(t *testing.T) {
	svc, _ := newTestService(t, fakeAuthorizer{global: true})
	ctx := context.Background()
	global := createSecret(t, svc, "ANY_ENV_SECRET", ScopeGlobal, "", "v")
	fields := map[string]bool{"tls_ca": false, "tls_cert": false, "tls_key": false, "ssh_key": false}
	for _, spec := range LegacyCatalog() {
		if _, ok := fields[spec.ValueColumn]; ok && spec.Table == "environments" {
			fields[spec.ValueColumn] = true
			if spec.Linkable != (spec.ValueColumn != "ssh_key") {
				t.Errorf("environments.%s Linkable = %v", spec.ValueColumn, spec.Linkable)
			}
			if !spec.EnvScoped {
				t.Errorf("environments.%s lost EnvScoped", spec.ValueColumn)
			}
		}
	}
	for field, found := range fields {
		if !found {
			t.Errorf("environments.%s missing from the catalogue", field)
		}
		err := svc.Link(ctx, "user1", envTarget("envAAA", field), global.ID)
		if field == "ssh_key" && !errors.Is(err, ErrNotLinkable) {
			t.Errorf("Link environments.ssh_key: err = %v, want ErrNotLinkable", err)
		}
		if field != "ssh_key" && err != nil {
			t.Errorf("Link environments.%s: %v", field, err)
		}
	}
}

// TestLinkViewOf covers the three states a form is shown: an own value, a live
// link and a link whose secret is gone.
func TestLinkViewOf(t *testing.T) {
	svc, database := newTestService(t, &useAuthorizer{allowed: map[string]bool{"": true}})
	ctx := context.Background()
	seedRegistry(t, svc, database, "reg1", "ghcr", "own_pw")
	seedRegistry(t, svc, database, "reg2", "quay", "")
	sec := createSecret(t, svc, "GHCR_TOKEN", ScopeGlobal, "", "tok")

	if view, err := svc.LinkViewOf(ctx, registryTarget("reg1")); err != nil || view != nil {
		t.Fatalf("own value = %+v %v, want nil, nil", view, err)
	}

	if err := svc.Link(ctx, "user1", registryTarget("reg2"), sec.ID); err != nil {
		t.Fatalf("link: %v", err)
	}
	view, err := svc.LinkViewOf(ctx, registryTarget("reg2"))
	if err != nil || view == nil || view.SecretID != sec.ID || view.Name != "GHCR_TOKEN" ||
		view.Version != sec.Version || view.Scope != ScopeGlobal || view.Missing {
		t.Fatalf("linked = %+v %v", view, err)
	}

	if _, err := database.Exec("PRAGMA foreign_keys = OFF"); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec("DELETE FROM secrets WHERE id = ?", sec.ID); err != nil {
		t.Fatalf("deleting secret: %v", err)
	}
	view, err = svc.LinkViewOf(ctx, registryTarget("reg2"))
	if err != nil || view == nil || view.SecretID != sec.ID || !view.Missing {
		t.Fatalf("broken = %+v %v, want a missing marker naming %s", view, err, sec.ID)
	}
}
