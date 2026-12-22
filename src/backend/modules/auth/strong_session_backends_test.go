// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package auth

import (
	"database/sql"
	"testing"
	"time"

	"github.com/rs/xid"

	coreauth "github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/contracts/signin"
	"github.com/therealmcsparrow/mcharbor/internal/backendtest"
)

func TestStrongSessionsAndProofsOnEveryBackend(t *testing.T) {
	backendtest.Each(t, func(t *testing.T, database *sql.DB) {
		ctx, svc, user := t.Context(), coreauth.NewService(database), "u-"+xid.New().String()
		if _, err := database.Exec(`INSERT INTO users (id, username, password_hash) VALUES (?, ?, 'x')`, user, user); err != nil {
			t.Fatal(err)
		}
		session, err := svc.CreateSessionContext(ctx, user)
		if err != nil {
			t.Fatal(err)
		}
		if err := svc.MarkStrongSession(ctx, session, "passkey"); err != nil {
			t.Fatal(err)
		}
		if strong, err := svc.StrongSession(ctx, session); err != nil || !strong {
			t.Fatalf("StrongSession = %v, %v", strong, err)
		}
		spend := func(proof string) bool {
			_, err := svc.MintSudoWindow(ctx, user, session, signin.SudoScopePasskeys, "", proof, nil)
			return err == nil
		}
		proof, err := svc.MintStepUpProof(ctx, user, session)
		if err != nil {
			t.Fatal(err)
		}
		if !spend(proof) || spend(proof) {
			t.Fatal("a proof must work exactly once")
		}
		if proof, err = svc.MintStepUpProof(ctx, user, session); err != nil {
			t.Fatal(err)
		}
		if _, err := database.Exec(`UPDATE step_up_proofs SET expires_at = ? WHERE user_id = ?`, time.Now().Add(-time.Second).UTC().Format(time.RFC3339), user); err != nil {
			t.Fatal(err)
		}
		if spend(proof) {
			t.Fatal("an expired proof worked")
		}
	})
}
