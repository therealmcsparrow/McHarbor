// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package scans

import (
	"context"
	"errors"
	"testing"
	"time"

	plugin "github.com/therealmcsparrow/mcharbor/core/plugin"
)

func seedSBOM(t *testing.T, store *SBOMStore, digest, ref, env, format string, pkgs ...SBOMPackage) SBOMRecord {
	t.Helper()
	rec, err := store.Save(context.Background(), SBOMRecord{ImageDigest: digest, Format: format, ImageRef: ref, Scanner: "trivy", EnvironmentID: env}, []byte(`{"doc":"`+digest+`"}`), pkgs)
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	return rec
}

func TestSBOMStoreSearch(t *testing.T) {
	ctx := context.Background()
	store := NewSBOMStore(migratedScansDB(t))
	seedSBOM(t, store, "sha256:aaa", "app:1", "env-a", plugin.SBOMFormatCycloneDX,
		SBOMPackage{Name: "log4j-core", Version: "2.14.1", Type: "maven"},
		SBOMPackage{Name: "openssl", Version: "3.0.11", Type: "deb"})
	seedSBOM(t, store, "sha256:bbb", "app:2", "env-b", plugin.SBOMFormatCycloneDX,
		SBOMPackage{Name: "log4j-core", Version: "2.17.1", Type: "maven"})
	seedSBOM(t, store, "sha256:ccc", "db:1", "env-a", plugin.SBOMFormatSPDX,
		SBOMPackage{Name: "Log4J-Core", Version: "2.9.0", Type: "maven"})

	all, err := store.SearchPackages(ctx, "LOG4J", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 3 {
		t.Fatalf("case-insensitive substring search found %d hits, want 3: %+v", len(all), all)
	}

	below, err := store.SearchPackages(ctx, "log4j-core", "2.15.0")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, h := range below {
		got[h.ImageDigest] = h.Version
	}
	if len(got) != 2 || got["sha256:aaa"] != "2.14.1" || got["sha256:ccc"] != "2.9.0" {
		t.Fatalf("below 2.15.0 = %+v, want aaa@2.14.1 and ccc@2.9.0 (2.9.0 sorts below 2.15.0 numerically)", got)
	}

	// A wildcard in the query is literal, not a pattern.
	wild, err := store.SearchPackages(ctx, "%", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(wild) != 0 {
		t.Fatalf("%% matched %d packages; LIKE metacharacters must be escaped", len(wild))
	}
}

func TestSBOMStoreSaveReplacesPackages(t *testing.T) {
	ctx := context.Background()
	store := NewSBOMStore(migratedScansDB(t))
	first := seedSBOM(t, store, "sha256:aaa", "app:1", "env-a", plugin.SBOMFormatCycloneDX, SBOMPackage{Name: "old", Version: "1"})
	second := seedSBOM(t, store, "sha256:aaa", "app:1", "env-a", plugin.SBOMFormatCycloneDX, SBOMPackage{Name: "new", Version: "2"})
	if first.ID != second.ID {
		t.Fatalf("regenerating the same digest+format made a second row")
	}
	hits, err := store.SearchPackages(ctx, "old", "")
	if err != nil || len(hits) != 0 {
		t.Fatalf("packages of the replaced SBOM are still searchable: %+v, %v", hits, err)
	}
	pkgs, total, err := store.Packages(ctx, "sha256:aaa", "", 1, 25)
	if err != nil || total != 1 || pkgs[0].Name != "new" {
		t.Fatalf("Packages = %+v, %d, %v", pkgs, total, err)
	}
	if _, _, err := store.Document(ctx, "sha256:aaa", plugin.SBOMFormatSPDX); !errors.Is(err, ErrSBOMNotStored) {
		t.Fatalf("missing format error = %v, want ErrSBOMNotStored", err)
	}
	if rec, doc, err := store.Document(ctx, "sha256:aaa", plugin.SBOMFormatCycloneDX); err != nil || string(doc) != `{"doc":"sha256:aaa"}` || rec.PackageCount != 1 {
		t.Fatalf("Document = %+v, %q, %v", rec, doc, err)
	}
}

// TestJoinSearchHidesOtherEnvironments pins the tenancy rule: a hit whose
// image neither runs in nor was generated from a readable environment is
// dropped, while one running in a readable environment is kept.
func TestJoinSearchHidesOtherEnvironments(t *testing.T) {
	hits := []PackageHit{
		{ImageDigest: "sha256:runs-here", SBOMPackage: SBOMPackage{Name: "x", Version: "1"}},
		{ImageDigest: "sha256:generated-here", SBOMPackage: SBOMPackage{Name: "x", Version: "1"}},
		{ImageDigest: "sha256:elsewhere", SBOMPackage: SBOMPackage{Name: "x", Version: "1"}},
	}
	refs := map[string]sbomOrigin{
		"sha256:runs-here":      {ref: "a:1", envID: "env-hidden"},
		"sha256:generated-here": {ref: "b:1", envID: "env-a"},
		"sha256:elsewhere":      {ref: "c:1", envID: "env-hidden"},
	}
	running := map[string][]SBOMContainerRef{
		"sha256:runs-here": {{EnvironmentID: "env-a", ContainerName: "web"}},
	}
	res := joinSearch(hits, refs, running, nil, map[string]bool{"env-a": true})
	if len(res.Hits) != 2 {
		t.Fatalf("got %d hits %+v, want 2", len(res.Hits), res.Hits)
	}
	if res.Hits[0].ImageDigest != "sha256:runs-here" || len(res.Hits[0].Containers) != 1 {
		t.Fatalf("running hit lost its containers: %+v", res.Hits[0])
	}
	if res.Hits[1].ImageDigest != "sha256:generated-here" || res.Hits[1].Containers == nil {
		t.Fatalf("not-running hit should be kept with an empty container list: %+v", res.Hits[1])
	}
	if res.Unreachable == nil {
		t.Fatal("Unreachable must be an empty array, not null")
	}
}

func TestSBOMStoreCoveredDigests(t *testing.T) {
	ctx := context.Background()
	store := NewSBOMStore(migratedScansDB(t))
	seedSBOM(t, store, "sha256:aaa", "app:1", "env-a", plugin.SBOMFormatCycloneDX)
	seedSBOM(t, store, "sha256:aaa", "app:1", "env-a", plugin.SBOMFormatSPDX)

	got, err := store.CoveredDigests(ctx, []string{"sha256:aaa", "sha256:zzz"})
	if err != nil {
		t.Fatal(err)
	}
	if !got["sha256:aaa"] || got["sha256:zzz"] || len(got) != 1 {
		t.Fatalf("covered = %+v, want only sha256:aaa", got)
	}
	if got, err := store.CoveredDigests(ctx, nil); err != nil || len(got) != 0 {
		t.Fatalf("empty input: %+v, %v", got, err)
	}
	many := make([]string, 0, 1200)
	for i := 0; i < 1199; i++ {
		many = append(many, "sha256:none"+string(rune('a'+i%26))+string(rune('a'+i/26%26)))
	}
	many = append(many, "sha256:aaa")
	if got, err := store.CoveredDigests(ctx, many); err != nil || !got["sha256:aaa"] {
		t.Fatalf("a digest in the last chunk was missed: %+v, %v", got, err)
	}
}

func TestSBOMStorePruneRemovesOldDocumentsAndPackages(t *testing.T) {
	ctx := context.Background()
	d := migratedScansDB(t)
	store := NewSBOMStore(d)
	old := seedSBOM(t, store, "sha256:old", "app:1", "env-a", plugin.SBOMFormatCycloneDX, SBOMPackage{Name: "libold", Version: "1"})
	seedSBOM(t, store, "sha256:new", "app:2", "env-a", plugin.SBOMFormatCycloneDX, SBOMPackage{Name: "libnew", Version: "1"})
	if _, err := d.Exec(`UPDATE image_sboms SET updated_at = '2020-01-01T00:00:00Z' WHERE id = ?`, old.ID); err != nil {
		t.Fatal(err)
	}

	n, err := store.PruneOlderThan(ctx, time.Now().AddDate(0, 0, -30))
	if err != nil || n != 1 {
		t.Fatalf("pruned %d, %v; want 1", n, err)
	}
	var docs, pkgs int
	if err := d.QueryRow(`SELECT COUNT(*) FROM image_sboms`).Scan(&docs); err != nil {
		t.Fatal(err)
	}
	if err := d.QueryRow(`SELECT COUNT(*) FROM sbom_packages WHERE name = 'libold'`).Scan(&pkgs); err != nil {
		t.Fatal(err)
	}
	if docs != 1 || pkgs != 0 {
		t.Fatalf("documents left %d (want 1), orphan packages %d (want 0)", docs, pkgs)
	}
}

func TestSBOMStorePurgeByRetentionHonoursZero(t *testing.T) {
	ctx := context.Background()
	d := migratedScansDB(t)
	store := NewSBOMStore(d)
	rec := seedSBOM(t, store, "sha256:old", "app:1", "env-a", plugin.SBOMFormatCycloneDX)
	if _, err := d.Exec(`UPDATE image_sboms SET updated_at = '2020-01-01T00:00:00Z' WHERE id = ?`, rec.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`INSERT INTO settings (key, value, category) VALUES ('retention_scan_days', '0', 'retention') ON CONFLICT(key) DO UPDATE SET value = '0'`); err != nil {
		t.Fatal(err)
	}
	if n, _, err := store.PurgeByRetention(ctx); err != nil || n != 0 {
		t.Fatalf("retention 0 must keep everything: pruned %d, %v", n, err)
	}
	if _, err := d.Exec(`UPDATE settings SET value = '90' WHERE key = 'retention_scan_days'`); err != nil {
		t.Fatal(err)
	}
	if n, days, err := store.PurgeByRetention(ctx); err != nil || n != 1 || days != 90 {
		t.Fatalf("pruned %d at %d days, %v; want 1 at 90", n, days, err)
	}
}
