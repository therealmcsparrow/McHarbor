// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	coredb "github.com/therealmcsparrow/mcharbor/core/db"
)

var (
	keyColumnDefRE  = regexp.MustCompile(`(?im)^\s*([a-z_][a-z0-9_]*)\s+([a-z]+(?:\([^)]*\))?)`)
	keyAddColumnRE  = regexp.MustCompile(`(?i)ALTER\s+TABLE\s+(\w+)\s+ADD\s+(?:COLUMN\s+)?(\w+)\s+([a-z]+(?:\([^)]*\))?)`)
	keyCreateTblRE  = regexp.MustCompile(`(?is)CREATE\s+TABLE\s+(?:IF\s+NOT\s+EXISTS\s+)?(\w+)\s*\((.*)\)`)
	keyCreateIdxRE  = regexp.MustCompile(`(?is)CREATE\s+(?:UNIQUE\s+)?INDEX\s+(?:IF\s+NOT\s+EXISTS\s+)?\w+\s+ON\s+(\w+)\s*\(([^)]*)\)`)
	keyTableKeyRE   = regexp.MustCompile(`(?i)(?:UNIQUE|PRIMARY\s+KEY)\s*\(([^)]*)\)`)
	keyInlineKeyRE  = regexp.MustCompile(`(?im)^\s*([a-z_][a-z0-9_]*)\s+\S+.*\b(?:PRIMARY\s+KEY|UNIQUE)\b`)
	unboundedTextRE = regexp.MustCompile(`(?i)^(text|nvarchar\(max\)|varchar\(max\))$`)
)

// TestMigrationKeysAreBoundedOnEveryDialect translates every migration the way the host does and fails
// when a column in an index, unique constraint or primary key is still unbounded text: MySQL refuses it
// (ERROR 1170) and SQL Server cannot index NVARCHAR(MAX). The host widens only columns keyed in a
// core migration or in the same CREATE TABLE, so a plugin declares any other indexed column bounded.
func TestMigrationKeysAreBoundedOnEveryDialect(t *testing.T) {
	files, err := filepath.Glob("../migrations/*.sql")
	if err != nil || len(files) == 0 {
		t.Fatalf("no migrations: %v", err)
	}
	sort.Strings(files)
	for _, d := range []coredb.Driver{coredb.DriverMySQL, coredb.DriverMSSQL} {
		types := map[string]string{} // table.column -> type
		var keyed []string           // table.column entries that sit in a key
		for _, f := range files {
			body, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			for _, stmt := range coredb.SplitStatements(string(body)) {
				out := coredb.TranslateStatement(d, stmt)
				if m := keyCreateTblRE.FindStringSubmatch(out); m != nil {
					table := strings.ToLower(m[1])
					for _, c := range keyColumnDefRE.FindAllStringSubmatch(m[2], -1) {
						if w := strings.ToUpper(c[1]); w == "UNIQUE" || w == "PRIMARY" || w == "FOREIGN" || w == "CHECK" || w == "CONSTRAINT" {
							continue
						}
						types[table+"."+strings.ToLower(c[1])] = c[2]
					}
					for _, k := range keyInlineKeyRE.FindAllStringSubmatch(m[2], -1) {
						keyed = append(keyed, table+"."+strings.ToLower(k[1]))
					}
					for _, k := range keyTableKeyRE.FindAllStringSubmatch(m[2], -1) {
						for _, c := range strings.Split(k[1], ",") {
							keyed = append(keyed, table+"."+strings.ToLower(strings.TrimSpace(c)))
						}
					}
				}
				if m := keyAddColumnRE.FindStringSubmatch(out); m != nil {
					types[strings.ToLower(m[1])+"."+strings.ToLower(m[2])] = m[3]
				}
				if m := keyCreateIdxRE.FindStringSubmatch(out); m != nil {
					for _, c := range strings.Split(m[2], ",") {
						keyed = append(keyed, strings.ToLower(m[1])+"."+strings.ToLower(strings.TrimSpace(c)))
					}
				}
			}
		}
		for _, k := range keyed {
			typ, known := types[k]
			if !known {
				t.Errorf("%v: key column %s has no declared type in the migrations", d, k)
			} else if unboundedTextRE.MatchString(typ) {
				t.Errorf("%v: %s is in a key but is %s; declare it VARCHAR(n)", d, k, typ)
			}
		}
	}
}
