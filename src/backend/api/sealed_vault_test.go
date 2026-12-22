// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package api

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"
)

var opensSecret = regexp.MustCompile(`\.(Decrypt|DecryptWithAAD|DecryptString)\(`)

// TestEverySecretReaderIsReviewedForTheSeal guards the sealed vault: a file that opens stored secrets is
// listed with what it does while sealed. A new one fails here until its author has decided: pass the
// error on wrapped with %w to a *Cause helper (refuse), run only in a job declared with
// unseal.HoldWhileSealed (hold), or answer from plain columns (plain).
func TestEverySecretReaderIsReviewedForTheSeal(t *testing.T) {
	const list = "testdata/sealed_vault_readers.txt"
	raw, err := os.ReadFile(list)
	if err != nil {
		t.Fatal(err)
	}
	reviewed := map[string]bool{}
	for _, line := range strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 || strings.HasPrefix(line, "#") {
			continue
		}
		if !slices.Contains([]string{"refuse", "hold", "plain", "host"}, fields[1]) {
			t.Errorf("%s: %q is not one of refuse, hold, plain, host", list, fields[1])
		}
		reviewed[fields[0]] = true
	}
	found := map[string]bool{}
	for _, root := range []string{"core", "modules", "internal"} {
		err := filepath.WalkDir(filepath.Join("..", root), func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			src, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if opensSecret.Match(src) {
				rel, err := filepath.Rel("..", path)
				if err != nil {
					return err
				}
				found[filepath.ToSlash(rel)] = true
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	var missing, stale []string
	for f := range found {
		if !reviewed[f] {
			missing = append(missing, f)
		}
	}
	for f := range reviewed {
		if !found[f] {
			stale = append(stale, f)
		}
	}
	sort.Strings(missing)
	sort.Strings(stale)
	if len(missing) > 0 {
		t.Errorf("these files open stored secrets and are not in %s; decide what each does while the vault is sealed:\n%s", list, strings.Join(missing, "\n"))
	}
	if len(stale) > 0 {
		t.Errorf("these files no longer open stored secrets, remove them from %s:\n%s", list, strings.Join(stale, "\n"))
	}
}
