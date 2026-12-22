// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package instancebackup

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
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

// TestSelectiveRestoreNeverTouchesTheSeal: the export of an install without the seal carries its
// "disabled" row. Copied by the "other" category, it would turn the target's seal off while the only
// wraps of its master go with it, and the next start would make a new key that opens nothing.
func TestSelectiveRestoreNeverTouchesTheSeal(t *testing.T) {
	src := newInstance(t, 1, "source-secret", "SOURCE CA")
	src.exec(t, `INSERT INTO seal_config (id, state, created_at, updated_at) VALUES ('seal', 'disabled', 'x', 'x')`)
	src.exec(t, `INSERT INTO seal_envelopes (id, seal_id, kind, wrapped, created_at, updated_at) VALUES ('env-old', 'old', 'passphrase', 'w', 'x', 'x')`)
	raw := export(t, src.source(), ExportOptions{Secret: Secret{Passphrase: passphrase}})

	dst := newInstance(t, 2, "target-secret", "TARGET CA")
	dst.sealOn(t, "seal1")
	target := dst.target()
	target.Sealed = true // on, and unsealed right now: the key is in memory
	if _, err := Restore(context.Background(), target, opener(raw), RestoreOptions{
		Secret: Secret{Passphrase: passphrase}, Mode: ModeSelective, Categories: allCategories, Actor: "admin",
	}); err != nil {
		t.Fatal(err)
	}
	if dst.count(t, `SELECT COUNT(*) FROM seal_config WHERE state = 'enabled' AND seal_id = 'seal1'`) != 1 {
		t.Fatal("a selective restore replaced this instance's seal")
	}
	if dst.count(t, `SELECT COUNT(*) FROM seal_envelopes WHERE id = 'env-seal1'`) != 1 || dst.count(t, `SELECT COUNT(*) FROM seal_envelopes`) != 1 {
		t.Fatal("a selective restore changed the wraps of this instance's master key")
	}
}

// TestSelectiveRestoreOfASealedExport: with a credential of its seal, single categories of a sealed
// export are re-sealed under this instance's keys; without one, or with a wrong one, nothing is written.
func TestSelectiveRestoreOfASealedExport(t *testing.T) {
	src := seedRingSource(t)
	src.sealOn(t, "seal1")
	src.exec(t, `UPDATE seal_config SET share_threshold = 2`)
	from := src.source()
	from.Sealed = true
	raw := export(t, from, ExportOptions{Secret: Secret{Passphrase: passphrase}})

	dst := newInstance(t, 2, "target-secret", "TARGET CA")
	dst.createRing(t)
	dst.exec(t, pluginTable)
	run := func(open SealOpener) (Result, error) {
		return Restore(context.Background(), dst.target(), opener(raw), RestoreOptions{
			Secret: Secret{Passphrase: passphrase}, Mode: ModeSelective, Categories: allCategories, Actor: "admin", OpenSeal: open,
		})
	}
	var refused *RefusedError
	if _, err := run(nil); !errors.As(err, &refused) || !slices.Contains(refused.Reasons, RefuseSealedExport) {
		t.Fatalf("without a credential = %v, want a sealed_export refusal", err)
	}
	if _, err := run(func(SealRecord) (_, _ []byte, _ error) { return nil, nil, errors.New("no") }); !errors.Is(err, ErrSealCredential) {
		t.Fatalf("wrong credential = %v, want ErrSealCredential", err)
	}
	if n := dst.count(t, `SELECT COUNT(*) FROM secrets`); n != 0 {
		t.Fatalf("a refused restore wrote %d secrets", n)
	}
	var got SealRecord
	res, err := run(func(rec SealRecord) (_, _ []byte, _ error) { got = rec; return bytes.Clone(src.key), nil, nil })
	if err != nil {
		t.Fatal(err)
	}
	if got.Config["seal_id"] != "seal1" || got.Config["share_threshold"] != "2" || len(got.Envelopes) != 1 || got.Envelopes[0]["wrapped"] != "w" {
		t.Fatalf("seal record = %+v", got)
	}
	if res.Plan.RestoresKeys || res.Plan.SealsTarget {
		t.Fatalf("a selective restore must leave this instance's keys and seal alone: %+v", res.Plan)
	}
	openAll(t, dst, dst.enc)
	if n := dst.count(t, `SELECT COUNT(*) FROM seal_config WHERE state = 'enabled'`); n != 0 {
		t.Fatal("the export's seal was copied")
	}
}
