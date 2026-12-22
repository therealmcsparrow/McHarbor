// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"sort"
	"strings"
	"testing"
)

// TestSealedSourceProjectsExactlyItsCatalogColumns holds the planner invariants for the sealed source:
// it is in the catalog, a collector fills it, and every row has exactly the promised columns.
func TestSealedSourceProjectsExactlyItsCatalogColumns(t *testing.T) {
	snap := &Snapshot{}
	snap.Governance.Sealed = []govSealedRow{{Environment: "prod", SealedVolumes: 2, Mode: "tpm", StorageReadable: true}}
	var promised []string
	for _, d := range sourceCatalog() {
		if d.Key == srcSealedVolumes {
			promised = append([]string(nil), d.Columns...)
		}
	}
	if len(promised) == 0 {
		t.Fatal("the sealed source is not in the planner's catalog")
	}
	sort.Strings(promised)
	rows, ok := projectSource(snap, srcSealedVolumes, 10).([]map[string]any)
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
	if _, ok := governanceJobs(context.Background(), nil, snap, Period{})[srcSealedVolumes]; !ok {
		t.Fatal("no collector job fills the sealed source")
	}
}

// TestSealedSectionShowsTheModePerEnvironment: the section lists each environment with its sealed
// volume count and mode, shows an unreadable mode as such rather than as plain, and says "not
// assessed" instead of an empty table when the source could not be read.
func TestSealedSectionShowsTheModePerEnvironment(t *testing.T) {
	snap := &Snapshot{Sources: []SourceStatus{{Key: srcSealedVolumes, OK: true}}}
	snap.Governance.Sealed = []govSealedRow{
		{Environment: "prod", SealedVolumes: 3, Mode: "tpm", StorageReadable: true},
		{Environment: "lab", SealedVolumes: 1, Mode: "", StorageReadable: false},
	}
	s := sealedSection(snap)
	var tbl *Block
	for i := range s.Blocks {
		if s.Blocks[i].Kind == BlockTable {
			tbl = &s.Blocks[i]
		}
	}
	if tbl == nil || len(tbl.Rows) != 2 {
		t.Fatalf("sealed table = %+v, want two rows", tbl)
	}
	if tbl.Rows[0][0].Text != "lab" || tbl.Rows[0][2].Text != "Not readable" {
		t.Errorf("first row %v, want lab with an unreadable mode", tbl.Rows[0])
	}
	if tbl.Rows[1][0].Text != "prod" || tbl.Rows[1][1].Text != "3" || tbl.Rows[1][2].Text != "TPM-protected folder" {
		t.Errorf("second row %v, want prod, 3, TPM-protected folder", tbl.Rows[1])
	}

	missing := sealedSection(&Snapshot{Sources: []SourceStatus{{Key: srcSealedVolumes, OK: false, Note: "boom"}}})
	for _, b := range missing.Blocks {
		if b.Kind == BlockTable {
			t.Fatal("an unreadable source still produced a table")
		}
	}
}
