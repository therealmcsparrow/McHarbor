// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package instancebackup

import (
	"bytes"
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/dbconfig"
	"github.com/therealmcsparrow/mcharbor/core/encryption"

	_ "github.com/therealmcsparrow/mcharbor/core/unseal" // registers the seal tables this test fills
)

func (in *instance) sealOn(t *testing.T, id string) {
	t.Helper()
	in.exec(t, `INSERT INTO seal_config (id, state, mode, seal_id, master_check, created_at, updated_at) VALUES ('seal', 'enabled', 'passphrase', ?, 'mc', 'x', 'x')`, id)
	in.exec(t, `INSERT INTO seal_envelopes (id, seal_id, kind, wrapped, created_at, updated_at) VALUES (?, ?, 'passphrase', 'w', 'x', 'x')`, "env-"+id, id)
	in.exec(t, `INSERT INTO seal_node_state (id, state, state_since, heartbeat_at, created_at, updated_at) VALUES ('node', 'unsealed', 'x', 'x', 'x', 'x')`)
	if err := os.Remove(filepath.Join(in.dir, ".encryption_key")); err != nil {
		t.Fatal(err)
	}
}

func (in *instance) count(t *testing.T, q string) int {
	t.Helper()
	var n int
	if err := in.db.QueryRow(q).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func fullRestore(t *testing.T, to *instance, target Target, raw []byte) Result {
	t.Helper()
	res, err := Restore(context.Background(), target, opener(raw), RestoreOptions{
		Secret: Secret{Passphrase: passphrase}, Mode: ModeFull, IncludeAudit: true, Actor: "admin", Via: "web", Emit: emit,
	})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// TestSealedExportHoldsNoKeyAndRestoresSealed guards the CEO's rule for backups: with the seal on the
// master key is not in the export even when the node holds it, and the restored instance starts sealed
// with its database connection still readable and no key file of the instance it replaced.
func TestSealedExportHoldsNoKeyAndRestoresSealed(t *testing.T) {
	src := newInstance(t, 1, "source-secret", "SOURCE CA")
	src.sealOn(t, "seal1")
	from := src.source()
	from.Sealed = true // the node is unsealed, so EncryptionKey is still set
	raw := export(t, from, ExportOptions{Secret: Secret{Passphrase: passphrase}})
	a, err := Open(bytes.NewReader(raw), Secret{Passphrase: passphrase})
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range a.Manifest.Blobs {
		if b.Path == KeyEncryption {
			t.Fatal("a sealed export carries the master key")
		}
	}
	closeTest(t, a)

	dst := newInstance(t, 2, "target-secret", "TARGET CA")
	if err := dbconfig.Save(dst.dir, dst.enc, dbconfig.Stored{Driver: "postgres", DSN: "postgres://db"}); err != nil {
		t.Fatal(err)
	}
	res := fullRestore(t, dst, dst.target(), raw)
	if !res.Plan.SealsTarget || res.Plan.RestoresKeys || !slices.Contains(res.Plan.Warnings, WarnStartsSealed) {
		t.Fatalf("plan = %+v", res.Plan)
	}
	if encryption.KeyFileExists(dst.dir) {
		t.Fatal("the replaced instance's key file was left in place")
	}
	stored, err := dbconfig.Load(dst.dir, encryption.NewSealed())
	if err != nil || stored.DSN != "postgres://db" {
		t.Fatalf("the database connection does not open while sealed: %+v, %v", stored, err)
	}
	if dst.count(t, `SELECT COUNT(*) FROM seal_envelopes WHERE seal_id = 'seal1'`) != 1 || dst.count(t, `SELECT COUNT(*) FROM seal_node_state`) != 0 {
		t.Fatal("the seal was not restored, or a node's state came along")
	}
	plan, _, err := PlanRestore(context.Background(), dst.target(), bytes.NewReader(raw), RestoreOptions{Secret: Secret{Passphrase: passphrase}, Mode: ModeSelective, Categories: []string{"settings"}})
	if err != nil || !slices.Contains(plan.Refusals, RefuseSealedExport) {
		t.Fatalf("single categories of a sealed export = %v, %v; want a refusal", plan.Refusals, err)
	}
}

// TestUnsealedExportTurnsTheSealOff guards the other direction: the export's key takes over, the old seal
// is gone, and the sealed instance's master is never written to the restore journal.
func TestUnsealedExportTurnsTheSealOff(t *testing.T) {
	_, raw := sourceWithData(t)
	dst := newInstance(t, 2, "target-secret", "TARGET CA")
	dst.sealOn(t, "seal2")
	target := dst.target()
	target.Sealed = true
	res := fullRestore(t, dst, target, raw)
	if !res.Plan.RestoresKeys || !slices.Contains(res.Plan.Warnings, WarnSealTurnsOff) {
		t.Fatalf("plan = %+v", res.Plan)
	}
	if n := dst.count(t, `SELECT COUNT(*) FROM seal_config`) + dst.count(t, `SELECT COUNT(*) FROM seal_envelopes`); n != 0 {
		t.Fatalf("%d rows of the replaced seal survived", n)
	}
	key, _, err := encryption.LoadMaster(dst.dir, "")
	if err != nil || !bytes.Equal(key, bytes.Repeat([]byte{1}, 32)) {
		t.Fatalf("the export's key is not in place: %v", err)
	}
}

func TestJournalOfASealedTargetHoldsNoMaster(t *testing.T) {
	_, raw := sourceWithData(t)
	dst := newInstance(t, 2, "target-secret", "TARGET CA")
	dst.sealOn(t, "seal2")
	target := dst.target()
	target.Sealed = true
	opts := RestoreOptions{Secret: Secret{Passphrase: passphrase}, Mode: ModeFull}
	plan, blobs, err := PlanRestore(context.Background(), target, bytes.NewReader(raw), opts)
	if err != nil {
		t.Fatal(err)
	}
	staging := filepath.Join(dst.dir, restoreDir, "r1")
	if err := os.MkdirAll(staging, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := writeDatabase(context.Background(), target, opener(raw), opts, plan, blobs, Intent{ID: "r1"}, staging); err != nil {
		t.Fatal(err)
	}
	j, ok, err := readJournal(dst.dir)
	if err != nil || !ok || j.OldKey != "" {
		t.Fatalf("journal = %+v, %v, %v; the sealed master must not be in it", j, ok, err)
	}
	if err := filepath.WalkDir(dst.dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasSuffix(p, ".db") {
			return err
		}
		b, err := os.ReadFile(p)
		if bytes.Contains(b, dst.key) || bytes.Contains(b, []byte(base64.StdEncoding.EncodeToString(dst.key))) {
			t.Errorf("%s holds the sealed master", filepath.Base(p))
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

// TestExportFromBeforeTheSealTurnsItOff is the same guard for an export that has no seal tables at all.
func TestExportFromBeforeTheSealTurnsItOff(t *testing.T) {
	src := newInstance(t, 1, "source-secret", "SOURCE CA")
	src.exec(t, `DROP TABLE seal_config`)
	src.exec(t, `DROP TABLE seal_envelopes`)
	raw := export(t, src.source(), ExportOptions{Secret: Secret{Passphrase: passphrase}})
	dst := newInstance(t, 2, "target-secret", "TARGET CA")
	dst.sealOn(t, "seal2")
	target := dst.target()
	target.Sealed = true
	fullRestore(t, dst, target, raw)
	if n := dst.count(t, `SELECT COUNT(*) FROM seal_config`) + dst.count(t, `SELECT COUNT(*) FROM seal_envelopes`); n != 0 {
		t.Fatalf("%d rows of the replaced seal survived; the next start would be sealed under a key nobody has", n)
	}
}
