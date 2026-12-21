// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package apikeys

import (
	"context"
	"fmt"
	"testing"
	"time"

	apikeysc "github.com/therealmcsparrow/mcharbor/core/contracts/apikeys"
)

// TestAlertReaderIgnoresShortLivedAndRevokedKeys: an exchanged CI key expires within the hour by
// design, so counting it would fire the expiry alert on every pipeline run; a revoked key is gone.
func TestAlertReaderIgnoresShortLivedAndRevokedKeys(t *testing.T) {
	database := openMigratedAPIKeysDB(t)
	now := time.Now().UTC()
	insert := `INSERT INTO api_keys (id, user_id, name, key_hash, key_prefix, scopes, expires_at, is_active, ephemeral, created_at, updated_at)
		VALUES (?, 'user-1', ?, ?, 'p', '[]', ?, ?, ?, ?, ?)`
	created := now.Add(-48 * time.Hour).Format(time.RFC3339)
	soon := now.Add(10 * time.Minute).Format(time.RFC3339)
	for _, k := range []struct {
		id        string
		active    int
		ephemeral int
	}{{"long", 1, 0}, {"child", 1, 1}, {"revoked", 0, 0}} {
		if _, err := database.Exec(insert, k.id, k.id, "h-"+k.id, soon, k.active, k.ephemeral, created, created); err != nil {
			t.Fatal(err)
		}
	}
	reader := NewAlertReader(database)
	for name, list := range map[string]func() (int, string, error){
		"by age": func() (int, string, error) {
			keys, err := reader.ActiveByAge(context.Background())
			return len(keys), firstID(keys), err
		},
		"expiring": func() (int, string, error) {
			keys, err := reader.ActiveExpiringAfter(context.Background(), now)
			return len(keys), firstID(keys), err
		},
	} {
		n, id, err := list()
		if err != nil || n != 1 || id != "long" {
			t.Errorf("%s listed %d keys, first %q (%v); want only the long-lived active key", name, n, id, err)
		}
	}
}

// TestAlertReaderExpiryKeepsTheSoonestBeyondTheLimit: the 1000-row cap must keep the keys that
// expire soonest, and a key that already expired must not take a slot from a live one.
func TestAlertReaderExpiryKeepsTheSoonestBeyondTheLimit(t *testing.T) {
	database := openMigratedAPIKeysDB(t)
	now := time.Now().UTC()
	tx, err := database.Begin()
	if err != nil {
		t.Fatal(err)
	}
	insert := `INSERT INTO api_keys (id, user_id, name, key_hash, key_prefix, scopes, expires_at, is_active, created_at, updated_at)
		VALUES (?, 'user-1', ?, ?, 'p', '[]', ?, 1, ?, ?)`
	created := now.Add(-time.Hour).Format(time.RFC3339)
	for i := 0; i < 1001; i++ {
		id := fmt.Sprintf("far-%04d", i)
		if _, err := tx.Exec(insert, id, id, "h-"+id, now.Add(300*24*time.Hour).Format(time.RFC3339), created, created); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 5; i++ {
		id := fmt.Sprintf("gone-%d", i)
		if _, err := tx.Exec(insert, id, id, "h-"+id, now.Add(-time.Duration(i+1)*time.Hour).Format(time.RFC3339), created, created); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := tx.Exec(insert, "soon", "soon", "h-soon", now.Add(2*24*time.Hour).Format(time.RFC3339), created, created); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	keys, err := NewAlertReader(database).ActiveExpiringAfter(context.Background(), now)
	if err != nil {
		t.Fatal(err)
	}
	if len(keys) != 1000 || keys[0].ID != "soon" {
		t.Fatalf("listed %d keys, first %q; want 1000 with the soonest-expiring key first", len(keys), firstID(keys))
	}
}

func firstID(keys []apikeysc.KeyInfo) string {
	if len(keys) == 0 {
		return ""
	}
	return keys[0].ID
}
