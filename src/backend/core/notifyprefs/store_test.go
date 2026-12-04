// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package notifyprefs

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"

	coredb "github.com/therealmcsparrow/mcharbor/core/db"
	_ "modernc.org/sqlite"
)

func openMigrated(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "np.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Logf("close: %v", err)
		}
	})
	if err := coredb.Migrate(db, coredb.DriverSQLite); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	for _, id := range []string{"u1", "u2"} {
		if _, err := db.Exec(`INSERT INTO users (id, username, email, password_hash, created_at, updated_at) VALUES (?, ?, ?, 'x', 'now', 'now')`, id, id, id+"@x.test"); err != nil {
			t.Fatalf("seed user: %v", err)
		}
	}
	return db
}

func seed(t *testing.T, db *sql.DB, id, itemKey, createdAt string) {
	t.Helper()
	if _, err := db.Exec(`INSERT INTO in_app_notifications (id, level, title, message, item_key, created_at, updated_at) VALUES (?, 'info', 't', 'm', ?, ?, ?)`,
		id, itemKey, createdAt, createdAt); err != nil {
		t.Fatalf("seed notification: %v", err)
	}
}

func visibleIDs(t *testing.T, db *sql.DB, userID string) []string {
	t.Helper()
	rows, err := db.Query(`SELECT n.id FROM in_app_notifications n`+VisibilityJoins+` WHERE 1=1`+VisibilityCondition+` ORDER BY n.created_at`, userID)
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	defer closeRows(rows)
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return ids
}

func equalIDs(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestVisibilitySQLMatchesTheFourPolicyCases(t *testing.T) {
	db := openMigrated(t)
	ctx := context.Background()
	store := NewStore(db)
	seed(t, db, "n-off", "containers.deleted", "1")
	seed(t, db, "n-locked", "containers.started", "2")
	seed(t, db, "n-changeable", "containers.stopped", "3")
	seed(t, db, "n-default", "containers.created", "4")

	f := false
	if err := store.SavePolicies(ctx, []PolicyChange{
		{Item: "containers.deleted", Enabled: false},
		{Item: "containers.started", Enabled: true, UserChangeable: &f},
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.SavePreferences(ctx, "u1", []PreferenceChange{{Item: "containers.stopped", Enabled: false}}); err != nil {
		t.Fatal(err)
	}
	// A preference stored before the item was locked or turned off must be ignored, and kept.
	if _, err := db.Exec(`INSERT INTO user_notification_preferences (id, user_id, item_key, enabled, created_at, updated_at) VALUES ('p1','u1','containers.started',0,'n','n'), ('p2','u1','containers.deleted',1,'n','n')`); err != nil {
		t.Fatal(err)
	}

	if got := visibleIDs(t, db, "u1"); !equalIDs(got, []string{"n-locked", "n-default"}) {
		t.Fatalf("u1 sees %v", got)
	}
	if got := visibleIDs(t, db, "u2"); !equalIDs(got, []string{"n-locked", "n-changeable", "n-default"}) {
		t.Fatalf("u2 sees %v", got)
	}

	if err := store.SavePolicies(ctx, []PolicyChange{{Item: "containers.deleted", Enabled: true}}); err != nil {
		t.Fatal(err)
	}
	if got := visibleIDs(t, db, "u2"); len(got) != 4 {
		t.Fatalf("turning an item back on must show its history again, u2 sees %v", got)
	}
}

func TestSavePreferencesRefusesDisabledLockedAndUnknown(t *testing.T) {
	db := openMigrated(t)
	ctx := context.Background()
	store := NewStore(db)
	f := false
	if err := store.SavePolicies(ctx, []PolicyChange{
		{Item: "images.pulled", Enabled: false},
		{Item: "images.deleted", Enabled: true, UserChangeable: &f},
	}); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		item string
		want error
	}{
		{"images.pulled", ErrItemDisabled},
		{"images.deleted", ErrItemLocked},
		{"nope.nope", ErrUnknownItem},
	}
	for _, c := range cases {
		err := store.SavePreferences(ctx, "u1", []PreferenceChange{{Item: "containers.created", Enabled: false}, {Item: c.item, Enabled: false}})
		if !errors.Is(err, c.want) {
			t.Errorf("%s: got %v want %v", c.item, err, c.want)
		}
	}
	prefs, err := store.Preferences(ctx, "u1")
	if err != nil {
		t.Fatal(err)
	}
	if len(prefs) != 0 {
		t.Fatalf("a refused update must write nothing, got %v", prefs)
	}
}

func TestPolicyDisabledIgnoresUserChangeableAndDefaultsDeleteTheRow(t *testing.T) {
	db := openMigrated(t)
	ctx := context.Background()
	store := NewStore(db)
	f := false
	if err := store.SavePolicies(ctx, []PolicyChange{{Item: "stacks.created", Enabled: false, UserChangeable: &f}}); err != nil {
		t.Fatal(err)
	}
	policies, err := store.Policies(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if p := policies["stacks.created"]; p.Enabled || !p.UserChangeable {
		t.Fatalf("user_changeable must be ignored while off, got %+v", p)
	}
	if err := store.SavePolicies(ctx, []PolicyChange{{Item: "stacks.created", Enabled: true}}); err != nil {
		t.Fatal(err)
	}
	if policies, err = store.Policies(ctx); err != nil {
		t.Fatal(err)
	}
	if _, ok := policies["stacks.created"]; ok {
		t.Fatal("a default policy must not leave a row")
	}
}

func TestBackfillStampsOldRowsAndIsIdempotent(t *testing.T) {
	db := openMigrated(t)
	ctx := context.Background()
	for _, r := range []struct{ id, action, entity string }{
		{"a", "container.start", "container"}, {"b", "", ""}, {"c", "alert.firing", "alert"},
	} {
		if _, err := db.Exec(`INSERT INTO in_app_notifications (id, level, title, message, action, entity_type, created_at, updated_at) VALUES (?, 'info','t','m', NULLIF(?,''), NULLIF(?,''), 'n','n')`, r.id, r.action, r.entity); err != nil {
			t.Fatal(err)
		}
	}
	n, err := BackfillItemKeys(ctx, db)
	if err != nil || n != 3 {
		t.Fatalf("first pass n=%d err=%v", n, err)
	}
	n, err = BackfillItemKeys(ctx, db)
	if err != nil || n != 0 {
		t.Fatalf("second pass must be a no-op, n=%d err=%v", n, err)
	}
	var key string
	if err := db.QueryRow(`SELECT item_key FROM in_app_notifications WHERE id='c'`).Scan(&key); err != nil || key != "alerts.fired" {
		t.Fatalf("key=%q err=%v", key, err)
	}
}
