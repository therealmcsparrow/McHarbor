// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package appstore

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// retiredDocsPrefixes lists documentation URL prefixes that no longer resolve.
var retiredDocsPrefixes = []struct{ prefix, reason string }{
	{"https://docs.maintainerr.info/latest/", "Maintainerr moved its docs; the installation guide is at https://docs.maintainerr.info/installation/"},
}

// TestCatalogEntriesDoNotLinkRetiredDocsPrefixes keeps a moved documentation site from shipping a 404 link. It reads
// the per-app files and the generated index.json, because catalog.yml publishes the index and the loader skips it.
func TestCatalogEntriesDoNotLinkRetiredDocsPrefixes(t *testing.T) {
	dir := filepath.Join("..", "..", "..", "..", "apps")
	catalog, err := loadCatalogDirectory(dir)
	if err != nil {
		t.Fatalf("loadCatalogDirectory returned error: %v", err)
	}
	if len(catalog.Apps) == 0 {
		t.Fatal("catalog under apps/ is empty")
	}

	for _, app := range catalog.Apps {
		links := []struct{ field, url string }{{"docsUrl", app.DocsURL}, {"website", app.Website}}
		for _, link := range links {
			for _, retired := range retiredDocsPrefixes {
				if strings.HasPrefix(link.url, retired.prefix) {
					t.Errorf("apps/%s.json: %s %q starts with retired prefix %q (%s)", app.Slug, link.field, link.url, retired.prefix, retired.reason)
				}
			}
		}
	}

	index, err := os.ReadFile(filepath.Join(dir, "index.json"))
	if err != nil {
		t.Fatalf("reading apps/index.json: %v", err)
	}
	for _, retired := range retiredDocsPrefixes {
		if n := strings.Count(string(index), `"`+retired.prefix); n > 0 {
			t.Errorf("apps/index.json: %d link(s) start with retired prefix %q (%s); run node scripts/apps/build-index.mjs apps", n, retired.prefix, retired.reason)
		}
	}
}
