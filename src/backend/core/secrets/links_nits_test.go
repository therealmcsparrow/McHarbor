// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"errors"
	"testing"
)

// TestLinkMissingSecretDoesNotAnswerWithoutSecretsUse pins that an unknown
// secret id answers like a refused one until the caller holds secrets.use, so
// the id space cannot be probed.
func TestLinkMissingSecretDoesNotAnswerWithoutSecretsUse(t *testing.T) {
	ctx := context.Background()

	denied := &useAuthorizer{allowed: map[string]bool{}}
	svc, database := newTestService(t, denied)
	seedRegistry(t, svc, database, "reg1", "ghcr", "")
	if err := svc.Link(ctx, "user1", registryTarget("reg1"), "no-such-secret"); !errors.Is(err, ErrLinkScopeDenied) {
		t.Fatalf("a caller without secrets.use probed a missing id: err = %v", err)
	}

	granted := &useAuthorizer{allowed: map[string]bool{"": true}}
	svc, database = newTestService(t, granted)
	seedRegistry(t, svc, database, "reg1", "ghcr", "")
	if err := svc.Link(ctx, "user1", registryTarget("reg1"), "no-such-secret"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a caller with secrets.use got err = %v, want ErrNotFound", err)
	}
}

// TestLinkWriteRechecksSecretInsideTransaction pins that the secret read before
// the transaction is not trusted inside it: a secret deleted or adopted as a
// system copy in between writes no pointer.
func TestLinkWriteRechecksSecretInsideTransaction(t *testing.T) {
	ctx := context.Background()
	svc, database := newTestService(t, fakeAuthorizer{global: true})
	seedRegistry(t, svc, database, "reg1", "ghcr", "own_pw")
	sec := createSecret(t, svc, "REGISTRY_GHCR", ScopeGlobal, "", "v")
	target := registryTarget("reg1")
	spec, err := linkableSpec(target)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := database.Exec("UPDATE secrets SET system = 1 WHERE id = ?", sec.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.writeLink(ctx, spec, target, sec); !errors.Is(err, ErrLinkSystemSecret) {
		t.Fatalf("a secret turned system mid-link was written: err = %v", err)
	}
	if _, err := database.Exec("DELETE FROM secrets WHERE id = ?", sec.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.writeLink(ctx, spec, target, sec); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a secret deleted mid-link was written: err = %v", err)
	}
	pointer, legacy := registryState(t, database, "reg1")
	if pointer.Valid && pointer.String != "" {
		t.Errorf("pointer written for a vanished secret: %q", pointer.String)
	}
	if legacy.String == "" {
		t.Error("the own value was cleared by a refused link")
	}
}

// TestCheckLinkRefusesWithoutWriting is the direct CheckLink test: the same
// refusals as Link, and a pass leaves the row alone.
func TestCheckLinkRefusesWithoutWriting(t *testing.T) {
	ctx := context.Background()
	svc, database := newTestService(t, &useAuthorizer{allowed: map[string]bool{"": true}})
	seedRegistry(t, svc, database, "reg1", "ghcr", "own_pw")
	envSecret := createSecret(t, svc, "ENV_KEY", ScopeEnvironment, "envAAA", "e")
	global := createSecret(t, svc, "GLOBAL_KEY", ScopeGlobal, "", "g")
	target := registryTarget("reg1")

	if err := svc.CheckLink(ctx, "user1", target, envSecret.ID); !errors.Is(err, ErrLinkScopeDenied) {
		t.Fatalf("an environment secret passed CheckLink on a global row: err = %v", err)
	}
	if err := svc.CheckLink(ctx, "user1", LinkTarget{Table: "registries", Field: "url"}, global.ID); !errors.Is(err, ErrNotLinkable) {
		t.Fatalf("a non-linkable column passed CheckLink: err = %v", err)
	}
	if err := svc.CheckLink(ctx, "user1", LinkTarget{Table: "registries", Field: "password"}, global.ID); err != nil {
		t.Fatalf("a row not inserted yet must pass: %v", err)
	}
	if err := svc.CheckLink(ctx, "user1", target, global.ID); err != nil {
		t.Fatalf("a valid link failed CheckLink: %v", err)
	}
	pointer, legacy := registryState(t, database, "reg1")
	if pointer.Valid && pointer.String != "" || legacy.String == "" {
		t.Errorf("CheckLink wrote: pointer %q legacy set %v", pointer.String, legacy.String != "")
	}
	if n := referenceCount(t, database, "resource_type LIKE 'link:%'"); n != 0 {
		t.Errorf("CheckLink wrote %d reference rows", n)
	}
}

// TestReadCredentialUserPointerDecryptFailureIsLoud pins that an unreadable user
// secret never falls back to the legacy column, unlike an adopted system copy.
func TestReadCredentialUserPointerDecryptFailureIsLoud(t *testing.T) {
	ctx := context.Background()
	svc, database := newTestService(t, fakeAuthorizer{global: true})
	loadTestRing(t, svc.enc)
	seedRegistry(t, svc, database, "reg1", "ghcr", "")
	sec := createSecret(t, svc, "REGISTRY_GHCR", ScopeGlobal, "", "v")
	target := registryTarget("reg1")
	if err := svc.Link(ctx, "user1", target, sec.ID); err != nil {
		t.Fatal(err)
	}
	foreign, err := svc.enc.EncryptWithAAD("v", VaultAAD("another-secret-id"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec("UPDATE secrets SET value = ? WHERE id = ?", foreign, sec.ID); err != nil {
		t.Fatal(err)
	}
	pointer, legacy := registryState(t, database, "reg1")
	got, err := svc.ReadCredential(ctx, target, pointer, legacy.String)
	if err == nil || got != "" {
		t.Fatalf("an undecryptable user secret read as %q, err %v", got, err)
	}
	if errors.Is(err, ErrLinkedSecretMissing) {
		t.Errorf("a decrypt failure was reported as a missing secret: %v", err)
	}
}

// TestConfigLinkInfoShowsAMalformedEntryAsBroken pins that one bad entry in the
// reserved key marks only that field Missing and never fails the whole view.
func TestConfigLinkInfoShowsAMalformedEntryAsBroken(t *testing.T) {
	ctx := context.Background()
	svc, _ := newTestService(t, fakeAuthorizer{global: true})
	sec := createSecret(t, svc, "SMTP_PASSWORD", ScopeGlobal, "", "v")

	info, err := svc.ConfigLinkInfo(ctx, map[string]string{
		ConfigLinksKey: `{"password": "` + sec.ID + `", "token": 5}`,
	})
	if err != nil {
		t.Fatalf("a malformed entry failed the view: %v", err)
	}
	if got := info["password"]; got.Missing || got.Name != "SMTP_PASSWORD" {
		t.Errorf("the intact field = %+v, want the linked secret", got)
	}
	if got, ok := info["token"]; !ok || !got.Missing {
		t.Errorf("the malformed field = %+v (present %v), want Missing", got, ok)
	}

	info, err = svc.ConfigLinkInfo(ctx, map[string]string{ConfigLinksKey: `not json`})
	if err != nil {
		t.Fatalf("unparseable links failed the view: %v", err)
	}
	if got, ok := info[ConfigLinksKey]; !ok || !got.Missing {
		t.Errorf("unparseable links = %v, want the reserved key reported Missing", info)
	}
}

// failOnRef installs a trigger that aborts the delete of one reference row, so
// a sweep that deletes several can be made to fail part-way.
func failOnRef(t *testing.T, svc *Service, resourceID string) {
	t.Helper()
	if _, err := svc.db.Exec(`CREATE TRIGGER fail_ref BEFORE DELETE ON secret_references
		WHEN old.resource_id = '` + resourceID + `' BEGIN SELECT RAISE(ABORT, 'forced'); END`); err != nil {
		t.Fatal(err)
	}
}

func seedOrphans(t *testing.T, svc *Service, secretID string, ids ...string) {
	t.Helper()
	for _, id := range ids {
		if err := svc.TouchReference(context.Background(), SecretReference{
			SecretID: secretID, ResourceType: linkResourcePrefix + "registries", ResourceID: id, AppliedVersion: 1,
		}); err != nil {
			t.Fatal(err)
		}
	}
}

// TestPruneOrphanedLinkReferencesIsOneTransaction pins that a failure part-way
// through the sweep leaves every orphan in place instead of half of them.
func TestPruneOrphanedLinkReferencesIsOneTransaction(t *testing.T) {
	ctx := context.Background()
	svc, database := newTestService(t, fakeAuthorizer{global: true})
	sec := createSecret(t, svc, "REGISTRY_GHCR", ScopeGlobal, "", "v")
	seedOrphans(t, svc, sec.ID, "ghost1", "ghost2")
	failOnRef(t, svc, "ghost2")

	if _, err := svc.PruneOrphanedLinkReferences(ctx); err == nil {
		t.Fatal("the forced failure did not surface")
	}
	if n := referenceCount(t, database, "resource_type = 'link:registries'"); n != 2 {
		t.Errorf("orphan rows = %d after a failed sweep, want both kept", n)
	}
}

// TestPruneOrphanedLinkReferencesBuildsCatalogOnce pins that the catalogue is
// indexed once per sweep rather than once per reference probed.
func TestPruneOrphanedLinkReferencesBuildsCatalogOnce(t *testing.T) {
	ctx := context.Background()
	svc, _ := newTestService(t, fakeAuthorizer{global: true})
	sec := createSecret(t, svc, "REGISTRY_GHCR", ScopeGlobal, "", "v")
	seedOrphans(t, svc, sec.ID, "ghost1", "ghost2", "ghost3")

	previous := linkCatalog
	calls := 0
	linkCatalog = func() []LegacyColumn { calls++; return previous() }
	t.Cleanup(func() { linkCatalog = previous })

	if removed, err := svc.PruneOrphanedLinkReferences(ctx); err != nil || removed != 3 {
		t.Fatalf("removed %d, err %v, want 3", removed, err)
	}
	if calls != 1 {
		t.Errorf("the catalogue was built %d times for one sweep, want 1", calls)
	}
}

// TestDeleteRetriesWhenAReferenceLandsBetweenCheckAndDelete pins the retry path: a
// reference committed by another connection after the checks fails the first
// attempt as busy, and the retry sees it and refuses instead of deleting.
func TestDeleteRetriesWhenAReferenceLandsBetweenCheckAndDelete(t *testing.T) {
	ctx := context.Background()
	svc, database := newTestService(t, fakeAuthorizer{global: true})
	sec := createSecret(t, svc, "REGISTRY_GHCR", ScopeGlobal, "", "v")

	calls := 0
	afterDeleteChecks = func() {
		calls++
		if calls == 1 {
			if err := svc.TouchReference(ctx, SecretReference{
				SecretID: sec.ID, ResourceType: "container", ResourceID: "c1", AppliedVersion: 1,
			}); err != nil {
				t.Error(err)
			}
		}
	}
	t.Cleanup(func() { afterDeleteChecks = nil })

	if err := svc.Delete(ctx, sec.ID, false); !errors.Is(err, ErrInUse) {
		t.Fatalf("Delete = %v, want ErrInUse from the retry", err)
	}
	if calls != 1 {
		t.Errorf("hook ran %d times, want once: the retry stops at the check before it", calls)
	}
	if _, err := svc.ByID(ctx, sec.ID); err != nil {
		t.Errorf("the secret was deleted despite the concurrent reference: %v", err)
	}
	if n := referenceCount(t, database, "secret_id = ?", sec.ID); n != 1 {
		t.Errorf("reference rows = %d, want the concurrent one kept", n)
	}
}

// TestDeleteIsOneTransaction pins that the orphan prune a Delete runs is undone
// when the Delete itself fails, so a refused delete changes nothing.
func TestDeleteIsOneTransaction(t *testing.T) {
	ctx := context.Background()
	svc, database := newTestService(t, fakeAuthorizer{global: true})
	sec := createSecret(t, svc, "REGISTRY_GHCR", ScopeGlobal, "", "v")
	seedOrphans(t, svc, sec.ID, "ghost1", "ghost2")
	failOnRef(t, svc, "ghost2")

	if err := svc.Delete(ctx, sec.ID, true); err == nil {
		t.Fatal("the forced failure did not surface")
	}
	if _, err := svc.ByID(ctx, sec.ID); err != nil {
		t.Errorf("the secret is gone after a failed delete: %v", err)
	}
	if n := referenceCount(t, database, "resource_type = 'link:registries'"); n != 2 {
		t.Errorf("orphan rows = %d after a failed delete, want both kept", n)
	}
}
