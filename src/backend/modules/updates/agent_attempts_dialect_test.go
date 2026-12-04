// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package updates

import (
	"context"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/sqldialect"
)

// conditionalUpsertRE finds a WHERE that follows the update half of an upsert as each
// dialect spells it; MySQL and SQL Server reject that shape, so every claim would error.
var conditionalUpsertRE = regexp.MustCompile(`(?is)(ON\s+DUPLICATE\s+KEY\s+UPDATE|WHEN\s+MATCHED\s+THEN\s+UPDATE|DO\s+UPDATE\s+SET).*\bWHERE\b`)

// The claim's statements must survive the runtime rewrite as plain UPDATE / INSERT / SELECT,
// never as a conditional upsert MySQL or SQL Server refuses. Postgres accepts that form, so it
// is rewritten here only to prove the statements parse through its rules too.
func TestAgentAttemptClaimSQLIsPortable(t *testing.T) {
	dialects := map[string]func(string) string{
		"postgres": sqldialect.Postgres,
		"mysql":    sqldialect.MySQL,
		"mssql":    sqldialect.MSSQL,
	}
	for _, q := range claimStatements() {
		for name, rewrite := range dialects {
			out := rewrite(q)
			if name != "postgres" && conditionalUpsertRE.MatchString(out) {
				t.Errorf("%s: claim statement becomes a conditional upsert the server rejects:\n%s", name, out)
			}
		}
	}
}

// A claim whose database call fails must not send the update: the sweep reports the agent
// as skipped rather than treating an unknown claim as won.
func TestAgentUpdateClaimFailsClosed(t *testing.T) {
	f := newReturnFixture(t, "native")
	f.updater.ShareAttempts(f.db, "node-a")
	if _, err := f.db.Exec(`DROP TABLE agent_update_attempts`); err != nil {
		t.Fatal(err)
	}
	if f.updater.claimAttempt(context.Background(), "env1", "2026.12.01", false) {
		t.Fatal("a claim that errored was treated as won; it must fail closed")
	}
	store := newAttemptStore(f.db, "node-a")
	if won, err := store.claim(context.Background(), "env1", "2026.12.01", time.Now(), false); won || err == nil || errors.Is(err, context.Canceled) {
		t.Fatalf("claim on a missing table = (%v, %v), want (false, error)", won, err)
	}
}
