// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package instancebackup

import (
	"context"
	"testing"
)

// TestKeepModeKeepsARowThatCollidesOnAUniqueKey: settings rows carry an id primary key and a
// UNIQUE key column, and the target made its own row for the same key with another id. Keep mode
// keeps the target's row instead of failing the whole restore on UNIQUE(settings.key), and still
// adds the rows that collide with nothing.
func TestKeepModeKeepsARowThatCollidesOnAUniqueKey(t *testing.T) {
	_, raw := sourceWithData(t)
	dst := newInstance(t, 2, "target-secret", "TARGET CA")
	dst.exec(t, `INSERT INTO settings (id, key, value) VALUES ('target-own-id', 'branding_name', 'Fresh')`)

	if _, err := Restore(context.Background(), dst.target(), opener(raw), RestoreOptions{
		Secret: Secret{Passphrase: passphrase}, Mode: ModeSelective, Categories: []string{CategorySettings},
		Conflict: ConflictKeep, Actor: "admin", Emit: emit,
	}); err != nil {
		t.Fatalf("keep-mode restore: %v", err)
	}
	if got := dst.value(t, "branding_name"); got != "Fresh" {
		t.Fatalf("branding_name = %q; keep mode must keep the target's row", got)
	}
	if got := dst.value(t, "smtp_password"); got == "" {
		t.Fatal("a row that collides with nothing was not restored")
	}
}

// TestSelectiveRestoreTakesAnUnsealedToken: a token cell that was never sealed (an install that
// predates sealing it) is plain text; the restore fingerprints it with the target's key instead of
// refusing the whole selective restore.
func TestSelectiveRestoreTakesAnUnsealedToken(t *testing.T) {
	src := newInstance(t, 1, "source-secret", "SOURCE CA")
	src.createRing(t)
	const agentToken = "agt_plain_unsealed_token"
	src.exec(t, `INSERT INTO environments (id, name, connection_type, agent_token, agent_token_hash) VALUES ('e1', 'edge', 'agent', ?, ?)`,
		agentToken, src.enc.StableHash(agentToken))
	raw := src.export(t)
	dst := newInstance(t, 2, "target-secret", "TARGET CA")
	dst.createRing(t)
	if _, err := Restore(context.Background(), dst.target(), opener(raw), RestoreOptions{
		Secret: Secret{Passphrase: passphrase}, Mode: ModeSelective, Categories: []string{CategoryEnvironments}, Actor: "admin",
	}); err != nil {
		t.Fatalf("an unsealed token refused the restore: %v", err)
	}
	var id string
	if err := dst.db.QueryRow(`SELECT id FROM environments WHERE agent_token_hash = ?`, dst.enc.StableHash(agentToken)).Scan(&id); err != nil || id != "e1" {
		t.Fatalf("the unsealed token was not fingerprinted for the target: %q %v", id, err)
	}
}
