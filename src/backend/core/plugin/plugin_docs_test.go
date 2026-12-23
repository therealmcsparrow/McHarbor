// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package plugin

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var (
	docsSlugLine  = regexp.MustCompile("\\*\\*Slug\\*\\* `([a-z0-9-]+)`, \\*\\*version\\*\\* ([0-9.]+)")
	docsHostRange = regexp.MustCompile("\\*\\*Host range\\*\\* `([^`]+)`")
	docsTableRow  = regexp.MustCompile("(?m)^\\| (?:\\[[^\\]]+\\]\\([^)]+\\) \\| )?`([a-z0-9-]+)` \\|(?: [A-Z][^|]* \\|)? `?([0-9]+\\.[0-9]+\\.[0-9]+)`? \\|")
	yamlVersion   = regexp.MustCompile(`(?m)^version:\s*"?([^"\s]+)`)
	yamlHostRange = regexp.MustCompile(`(?m)^mcharbor:\s*"?([^"\r\n]+)`)
)

// TestPluginPagesNameTheReleasedVersion: 66 pages still named the version of three months before when
// 2026.12.03 came out, because nothing compared them with the manifest. A prerelease is not a page's business.
func TestPluginPagesNameTheReleasedVersion(t *testing.T) {
	root := filepath.Join("..", "..", "..", "..")
	pages := 0
	err := filepath.WalkDir(filepath.Join(root, ".documentation", "plugins"), func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".md") {
			return err
		}
		page, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		line := docsSlugLine.FindSubmatch(page)
		if line == nil {
			return nil
		}
		pages++
		manifest, err := os.ReadFile(filepath.Join(root, "src", "plugins", "Plugins", string(line[1]), "plugin.yaml"))
		if err != nil {
			t.Errorf("%s documents a plugin without a manifest: %v", path, err)
			return nil
		}
		version := string(yamlVersion.FindSubmatch(manifest)[1])
		if strings.Contains(version, "-") {
			return nil
		}
		if string(line[2]) != version {
			t.Errorf("%s says version %s, plugin.yaml says %s", path, line[2], version)
		}
		if host := docsHostRange.FindSubmatch(page); host != nil && string(host[1]) != string(yamlHostRange.FindSubmatch(manifest)[1]) {
			t.Errorf("%s says host range %s, plugin.yaml says %s", path, host[1], yamlHostRange.FindSubmatch(manifest)[1])
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if pages < 60 {
		t.Fatalf("only %d plugin pages found; the pages were not read as expected", pages)
	}
}

// TestPluginTablesNameEveryPlugin: the catalog page listed 78 plugins, most at 1.0.0, while 83 were released.
func TestPluginTablesNameEveryPlugin(t *testing.T) {
	root := filepath.Join("..", "..", "..", "..")
	manifests, err := filepath.Glob(filepath.Join(root, "src", "plugins", "Plugins", "*", "plugin.yaml"))
	if err != nil || len(manifests) < 80 {
		t.Fatalf("found %d manifests: %v", len(manifests), err)
	}
	for _, name := range []string{"catalog.md", "compatibility.md"} {
		page, err := os.ReadFile(filepath.Join(root, ".documentation", "plugins", name))
		if err != nil {
			t.Fatal(err)
		}
		listed := map[string]string{}
		for _, row := range docsTableRow.FindAllSubmatch(page, -1) {
			listed[string(row[1])] = string(row[2])
		}
		for _, path := range manifests {
			manifest, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			slug, version := filepath.Base(filepath.Dir(path)), string(yamlVersion.FindSubmatch(manifest)[1])
			if got := listed[slug]; got != version && !strings.Contains(version, "-") {
				t.Errorf("%s lists %s as %q, plugin.yaml says %s", name, slug, got, version)
			}
		}
	}
}
