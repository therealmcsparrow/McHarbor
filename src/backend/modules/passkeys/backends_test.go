// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package passkeys

import (
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/rs/xid"

	"github.com/therealmcsparrow/mcharbor/internal/backendtest"
)

func TestPasskeysOnEveryBackend(t *testing.T) {
	backendtest.Each(t, func(t *testing.T, database *sql.DB) {
		user := "u-" + xid.New().String()
		if _, err := database.Exec(`INSERT INTO users (id, username, password_hash) VALUES (?, ?, 'x')`, user, user); err != nil {
			t.Fatal(err)
		}
		svc := NewService(database)
		if _, err := svc.SetOrigin(t.Context(), testOrigin); err != nil {
			t.Fatal(err)
		}
		k, p := mustRegister(t, svc, user)
		for range 2 {
			if got, err := login(t, svc, k); err != nil || got != user {
				t.Fatalf("sign-in = %q, %v", got, err)
			}
		}
		items, err := svc.List(t.Context(), user)
		if err != nil || len(items) != 1 || items[0].LastUsedAt == nil {
			t.Fatalf("List = %+v, %v", items, err)
		}
		options, ticket, err := svc.BeginLogin(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		svc.now = func() time.Time { return time.Now().Add(challengeTTL + time.Second) }
		if _, err := svc.FinishLogin(t.Context(), ticket, k.get(t, options)); !errors.Is(err, errChallenge) {
			t.Fatalf("an expired challenge = %v", err)
		}
		svc.now = time.Now
		if err := svc.Delete(t.Context(), user, p.ID); err != nil {
			t.Fatal(err)
		}
	})
}
