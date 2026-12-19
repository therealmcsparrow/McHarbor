// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

func copyHits(t *testing.T, f *sourceFixture, value string) []secrets.LeakHit {
	t.Helper()
	idx, err := f.vault.LeakIndex(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var hits []secrets.LeakHit
	idx.Scan([]byte("x "+value+" y"), func(h secrets.LeakHit) {
		if h.SourceID != "" {
			hits = append(hits, h)
		}
	})
	return hits
}

// TestExternalCopyIsFingerprintedAtStoreAndSync: the leak scan finds a copy-mode value after it is
// copied, follows a sync to the new value, and forgets it when the source changes.
func TestExternalCopyIsFingerprintedAtStoreAndSync(t *testing.T) {
	f := newSourceFixture(t)
	src := f.addSource(t, "bao", "", 0)
	f.approve(t, "ext://bao/app/db#password", stackA)
	f.plugin.value = "first-Copied-Value"
	if _, err := f.fetch(t, "ext://bao/app/db#password", stackA); err != nil {
		t.Fatal(err)
	}
	hits := copyHits(t, f, "first-Copied-Value")
	if len(hits) != 1 || hits[0].Ref != "ext://bao/app/db#password" || hits[0].SourceID != src.ID {
		t.Fatalf("hits after the copy = %+v", hits)
	}
	f.plugin.value = "second-Copied-Value"
	if err := f.fetcher.Sync(t.Context(), "ext://bao/app/db#password"); err != nil {
		t.Fatal(err)
	}
	if len(copyHits(t, f, "first-Copied-Value")) != 0 || len(copyHits(t, f, "second-Copied-Value")) != 1 {
		t.Fatal("a sync did not replace the copy's prints")
	}
	if _, err := f.store.Update(t.Context(), src.ID, SourceRequest{Name: "bao", ProviderType: "demo_vault",
		Config: map[string]string{"address": "https://bao.test", "mount": "kv"}, CredentialsSecretID: f.credsID}); err != nil {
		t.Fatal(err)
	}
	if len(copyHits(t, f, "second-Copied-Value")) != 0 {
		t.Fatal("changing the source kept the dropped copy's prints")
	}
}
