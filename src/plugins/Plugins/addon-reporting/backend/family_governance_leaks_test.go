// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"sort"
	"strings"
	"testing"
)

// TestLeakSourceProjectsExactlyItsCatalogColumns holds the planner invariants for the leak source:
// it is in the catalog, a collector fills it, and every row has exactly the promised columns.
func TestLeakSourceProjectsExactlyItsCatalogColumns(t *testing.T) {
	snap := &Snapshot{}
	snap.Governance.Leaks = []govLeakRow{{ID: "f1", SecretName: "DB_PASS", Class: "leak", Kind: "compose", ResourceName: "shop", FirstSeen: "2026-12-19T09:00:00Z"}}
	var promised []string
	for _, d := range sourceCatalog() {
		if d.Key == srcLeakFindings {
			promised = append([]string(nil), d.Columns...)
		}
	}
	if len(promised) == 0 {
		t.Fatal("the leak source is not in the planner's catalog")
	}
	sort.Strings(promised)
	rows, ok := projectSource(snap, srcLeakFindings, 10).([]map[string]any)
	if !ok || len(rows) != 1 {
		t.Fatalf("projected %v", rows)
	}
	got := make([]string, 0, len(rows[0]))
	for k := range rows[0] {
		got = append(got, k)
	}
	sort.Strings(got)
	if strings.Join(got, ",") != strings.Join(promised, ",") {
		t.Fatalf("row columns %v, catalog promises %v", got, promised)
	}
	if _, ok := governanceJobs(context.Background(), nil, snap, Period{})[srcLeakFindings]; !ok {
		t.Fatal("no collector job fills the leak source")
	}
}

// TestHygieneLeaksSection: the section lists open findings leaks first, and says "not assessed"
// rather than "clean" when the leak scan could not be read.
func TestHygieneLeaksSection(t *testing.T) {
	snap := &Snapshot{Sources: []SourceStatus{{Key: srcLeakFindings, OK: true}}}
	snap.Governance.Leaks = []govLeakRow{
		{SecretName: "A_OLD", Class: "old_value", Kind: "build_logs", ResourceName: "web"},
		{SecretName: "Z_TOKEN", Class: "leak", Kind: "stack_env", ResourceName: "shop"},
	}
	s := leakSection(snap)
	var tbl *Block
	for i := range s.Blocks {
		if s.Blocks[i].Kind == BlockTable {
			tbl = &s.Blocks[i]
		}
	}
	if tbl == nil || len(tbl.Rows) != 2 || tbl.Rows[0][0].Text != "Z_TOKEN" {
		t.Fatalf("the leak table does not put the leak first: %+v", s.Blocks)
	}
	missing := leakSection(&Snapshot{})
	found := false
	for _, b := range missing.Blocks {
		if b.Kind == BlockCallout && b.Title == "Not assessed" {
			found = true
		}
	}
	if !found {
		t.Fatal("an unread leak scan reads as a clean result")
	}
}
