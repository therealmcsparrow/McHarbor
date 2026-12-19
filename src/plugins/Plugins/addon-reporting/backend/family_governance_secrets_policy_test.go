// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"strings"
	"testing"
)

// protectedTable returns the "Protected secrets" table of the secrets-hygiene report, if any.
func protectedTable(t *testing.T, snap *Snapshot) *Block {
	t.Helper()
	for _, s := range buildSecretsHygiene(govBuildCtx(t, TypeSecretsHygiene, snap)) {
		for i, bl := range s.Blocks {
			if bl.Kind == BlockTable && bl.Caption == "Protected secrets" {
				return &s.Blocks[i]
			}
		}
	}
	return nil
}

// TestSecretsHygieneProtectedSecrets: a secret with a policy of its own reaches the report with its
// mode, approvers and narrowing; a host that sends no policy adds no table.
func TestSecretsHygieneProtectedSecrets(t *testing.T) {
	snap := govFixture(t, true)
	if protectedTable(t, snap) != nil {
		t.Fatal("a vault with no policies produced a Protected secrets table")
	}
	rows := snap.Governance.Secrets
	rows[0].Policy = &govSecretPolicy{RevealMode: "two_person", RevealApprovers: 2, OnExpiry: "block", RevealPrincipals: 1, Pending: true}
	rows[1].Policy = &govSecretPolicy{RevealMode: "never", RevealApprovers: 1, OnExpiry: "warn", UsePrincipals: 3}

	tbl := protectedTable(t, snap)
	if tbl == nil || len(tbl.Rows) != 2 {
		t.Fatalf("protected table = %+v, want two rows", tbl)
	}
	text := func(r []Cell) string {
		parts := make([]string, len(r))
		for i, c := range r {
			parts[i] = c.Text
		}
		return strings.Join(parts, " | ")
	}
	all := text(tbl.Rows[0]) + "\n" + text(tbl.Rows[1])
	for _, want := range []string{"Two people | 2 | 1 listed principal | Anyone RBAC allows | Block | Awaiting approval",
		"Never | — | Anyone RBAC allows | 3 listed principals | Warn | No"} {
		if !strings.Contains(all, want) {
			t.Errorf("protected rows\n%s\nlack %q", all, want)
		}
	}
}
