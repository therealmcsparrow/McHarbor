// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package unseal

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
	core "github.com/therealmcsparrow/mcharbor/core/unseal"
)

type auditRecorder struct{ rows []audit.Entry }

func (a *auditRecorder) RecordContext(_ context.Context, _, _ string, e audit.Entry) error {
	a.rows = append(a.rows, e)
	return nil
}

func (a *auditRecorder) has(action, details string) bool {
	for _, e := range a.rows {
		if e.Action == action && strings.Contains(e.Details, details) {
			return true
		}
	}
	return false
}

func writeKey(t *testing.T, path, content string, mode os.FileMode) string {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
	return path
}

// restartWithFile boots the install sealed and runs the start-up auto-unseal against path.
func (f *fixture) restartWithFile(t *testing.T, path string) (problem string, rows *auditRecorder) {
	t.Helper()
	t.Setenv(core.AutoUnsealFileEnv, path)
	f.boot(t, encryption.NewSealed())
	f.ctl.AutoUnseal(context.Background())
	rows = &auditRecorder{}
	f.ctl.SetAuditor(context.Background(), rows)
	_, problem = f.ctl.AutoUnsealState()
	return problem, rows
}

// TestAutoUnsealFile guards the unattended start: a good file opens the node, and every file that is
// misplaced, readable by everyone, replaced or revoked leaves it sealed with an audited reason.
func TestAutoUnsealFile(t *testing.T) {
	f := newFixture(t)
	f.enable(t)
	ctx := context.Background()
	if _, err := f.svc.CreateAutoUnseal(ctx, "admin", AutoUnsealInput{Label: "node 1"}); !errors.Is(err, errNoCredential) {
		t.Fatalf("creating an auto-unseal key without a credential = %v", err)
	}
	key, err := f.svc.CreateAutoUnseal(ctx, "admin", AutoUnsealInput{Credential: Credential{Passphrase: pass1}, Label: "node 1"})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	good := writeKey(t, filepath.Join(dir, "good"), key.FileContent, 0o600)

	if problem, rows := f.restartWithFile(t, good); f.ctl.Sealed() || problem != "" || !rows.has(core.ActionUnsealed, key.ID) {
		t.Fatalf("a good file left the node sealed=%v, problem %q, audit %+v", f.ctl.Sealed(), problem, rows.rows)
	}
	f.assertValuesOpen(t)

	other := newFixture(t)
	other.enable(t)
	foreign, err := other.svc.CreateAutoUnseal(ctx, "admin", AutoUnsealInput{Credential: Credential{Passphrase: pass1}, Label: "x"})
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]string{
		core.AutoMissing:       filepath.Join(dir, "absent"),
		core.AutoNotRegular:    dir,
		core.AutoInsideDataDir: writeKey(t, filepath.Join(f.dataDir, "unseal.key"), key.FileContent, 0o600),
		core.AutoMalformed:     writeKey(t, filepath.Join(dir, "bad"), "not a key", 0o600),
		core.AutoStaleSeal:     writeKey(t, filepath.Join(dir, "foreign"), foreign.FileContent, 0o600),
	}
	if runtime.GOOS != "windows" {
		cases[core.AutoWorldReadable] = writeKey(t, filepath.Join(dir, "open"), key.FileContent, 0o644)
	}
	for want, path := range cases {
		problem, rows := f.restartWithFile(t, path)
		if !f.ctl.Sealed() || problem != want || !rows.has(core.ActionAutoUnsealRefused, want) {
			t.Fatalf("%s: sealed=%v, problem %q, audit %+v", want, f.ctl.Sealed(), problem, rows.rows)
		}
	}
	if f.config(t).FailedAttempts != 0 {
		t.Fatal("a refused file counted toward the lockout")
	}
	if _, err := f.svc.RevokeAutoUnseal(ctx, key.ID); err != nil {
		t.Fatal(err)
	}
	if problem, _ := f.restartWithFile(t, good); !f.ctl.Sealed() || problem != core.AutoRevoked {
		t.Fatalf("a revoked key: sealed=%v, problem %q", f.ctl.Sealed(), problem)
	}
}

func (f *fixture) enableShares(t *testing.T, threshold, count int) []string {
	t.Helper()
	res, err := f.svc.Enable(context.Background(), "admin", EnableInput{Openers: Openers{Mode: core.ModeShamir, ShareThreshold: threshold, ShareCount: count}})
	if err != nil || len(res.Shares) != count {
		t.Fatalf("Enable with shares = %d shares, %v", len(res.Shares), err)
	}
	return res.Shares
}

// TestSharesUnsealAtTheQuorum guards share mode: holders enter one share each, nothing opens below the
// threshold, and a typo, a repeat, a stranger's or a wrong share never spoils the quorum.
func TestSharesUnsealAtTheQuorum(t *testing.T) {
	f := newFixture(t)
	shares := f.enableShares(t, 2, 3)
	other := newFixture(t)
	foreign := other.enableShares(t, 2, 2)
	f.boot(t, encryption.NewSealed())
	ctx := context.Background()

	typo := []byte(shares[0])
	if i := len(typo) - 10; typo[i] == '7' {
		typo[i] = '8'
	} else {
		typo[i] = '7'
	}
	if _, err := f.svc.SubmitShare(ctx, string(typo)); !errors.Is(err, core.ErrShareChecksum) {
		t.Fatalf("a typo = %v", err)
	}
	if _, err := f.svc.SubmitShare(ctx, foreign[0]); !errors.Is(err, errShareStale) {
		t.Fatalf("a share of another set = %v", err)
	}
	if f.config(t).FailedAttempts != 0 {
		t.Fatal("a typo or an old share counted toward the lockout")
	}
	_, forged, err := core.ParseShare(shares[1])
	if err != nil {
		t.Fatal(err)
	}
	forged.Value[0] ^= 1
	text, err := core.FormatShare(f.config(t).SealID, forged)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.SubmitShare(ctx, text); !errors.Is(err, errBadCredential) || f.config(t).FailedAttempts != 1 {
		t.Fatalf("a forged share = %v, failures %d", err, f.config(t).FailedAttempts)
	}

	res, err := f.svc.SubmitShare(ctx, shares[2])
	if err != nil || res.Unsealed || res.Progress.Have != 1 || res.Progress.Need != 2 || !f.ctl.Sealed() {
		t.Fatalf("first share = %+v, %v, sealed %v", res, err, f.ctl.Sealed())
	}
	if _, err := f.svc.SubmitShare(ctx, shares[2]); !errors.Is(err, errShareDuplicate) {
		t.Fatalf("the same share twice = %v", err)
	}
	st, err := f.svc.Status(ctx)
	if err != nil || st.Shares == nil || st.Shares.Have != 1 || st.Shares.ID != "" {
		t.Fatalf("public status = %+v, %v; want progress without the session id", st.Shares, err)
	}
	if res, err = f.svc.SubmitShare(ctx, shares[0]); err != nil || !res.Unsealed || f.ctl.Sealed() {
		t.Fatalf("second share = %+v, %v", res, err)
	}
	f.assertValuesOpen(t)
	if f.config(t).FailedAttempts != 0 {
		t.Fatal("the unseal must reset the failure counter")
	}
	if _, err := f.svc.SubmitShare(ctx, shares[1]); !errors.Is(err, errAlreadyUnsealed) {
		t.Fatalf("a share on an unsealed node = %v", err)
	}
}

// TestShareSessionExpires guards a half-collected quorum: after 15 minutes its shares are gone.
func TestShareSessionExpires(t *testing.T) {
	f := newFixture(t)
	shares := f.enableShares(t, 2, 2)
	f.boot(t, encryption.NewSealed())
	ctx := context.Background()
	if _, err := f.svc.SubmitShare(ctx, shares[0]); err != nil {
		t.Fatal(err)
	}
	f.svc.now = func() time.Time { return time.Now().Add(shareSessionTTL + time.Second) }
	res, err := f.svc.SubmitShare(ctx, shares[1])
	if err != nil || res.Unsealed || res.Progress.Have != 1 {
		t.Fatalf("a share after the session expired = %+v, %v; want a new session", res, err)
	}
}

// TestQuorumApprovesOneOperationOfOneAdmin guards changes in share mode: the completed quorum works once,
// only for the administrator who asked.
func TestQuorumApprovesOneOperationOfOneAdmin(t *testing.T) {
	f := newFixture(t)
	shares := f.enableShares(t, 2, 3)
	ctx := context.Background()
	p, err := f.svc.StartSession(ctx, "admin")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.StartSession(ctx, "mallory"); !errors.Is(err, errSessionActive) {
		t.Fatalf("a second session = %v", err)
	}
	reshare := ReshareInput{Credential: Credential{SessionID: p.ID}, New: Openers{Passphrase: pass2}}
	if _, err := f.svc.SubmitShare(ctx, shares[0]); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Reshare(ctx, "admin", reshare); !errors.Is(err, errNoSession) {
		t.Fatalf("an incomplete quorum = %v", err)
	}
	if _, err := f.svc.SubmitShare(ctx, shares[1]); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Reshare(ctx, "mallory", reshare); !errors.Is(err, errNoSession) {
		t.Fatalf("another administrator's use of the quorum = %v", err)
	}
	if _, err := f.svc.Reshare(ctx, "admin", reshare); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Reshare(ctx, "admin", reshare); !errors.Is(err, errNoSession) {
		t.Fatalf("the quorum used twice = %v", err)
	}
	f.boot(t, encryption.NewSealed())
	if _, err := f.svc.SubmitShare(ctx, shares[0]); !errors.Is(err, errNotEnabled) {
		t.Fatalf("an old share after switching to a passphrase = %v", err)
	}
	if _, err := f.svc.Unseal(ctx, Credential{Passphrase: pass2}); err != nil {
		t.Fatal(err)
	}
	f.assertValuesOpen(t)
}

// TestRekeyVoidsEveryOldCredential guards the answer to a leak: after a rekey the old passphrase, recovery
// key and auto-unseal file open nothing, the new ones do, and every stored value still opens.
func TestRekeyVoidsEveryOldCredential(t *testing.T) {
	f := newFixture(t)
	first := f.enable(t)
	ctx := context.Background()
	oldFile, err := f.svc.CreateAutoUnseal(ctx, "admin", AutoUnsealInput{Credential: Credential{Passphrase: pass1}, Label: "node 1"})
	if err != nil {
		t.Fatal(err)
	}
	f.v1, err = f.enc.EncryptMaster("v1 value")
	if err != nil {
		t.Fatal(err)
	}
	before := f.enc.KeyMaterial()
	in := RekeyInput{Credential: Credential{Passphrase: pass1}, New: Openers{Passphrase: pass2}, Confirm: ConfirmRekey}
	f.ring.report.Needed = true
	var needed *previousNeededError
	if _, err := f.svc.Rekey(ctx, "admin", in); !errors.As(err, &needed) {
		t.Fatalf("a rekey while values need the older master = %v", err)
	}
	f.ring.report.Needed = false
	res, err := f.svc.Rekey(ctx, "admin", in)
	if err != nil || !res.RotationStarted || len(res.AutoUnsealKeys) != 1 || res.AutoUnsealKeys[0].Label != "node 1" {
		t.Fatalf("Rekey = %+v, %v", res, err)
	}
	if string(before) == string(f.enc.KeyMaterial()) {
		t.Fatal("the rekey kept the master")
	}
	f.assertValuesOpen(t)

	dir := t.TempDir()
	if problem, _ := f.restartWithFile(t, writeKey(t, filepath.Join(dir, "old"), oldFile.FileContent, 0o600)); problem != core.AutoStaleSeal {
		t.Fatalf("the old auto-unseal file: problem %q", problem)
	}
	for name, cred := range map[string]Credential{"passphrase": {Passphrase: pass1}, "recovery key": {RecoveryKey: first.RecoveryKey}} {
		if _, err := f.svc.Unseal(ctx, cred); !errors.Is(err, errBadCredential) {
			t.Fatalf("the old %s after a rekey = %v", name, err)
		}
	}
	if _, err := f.svc.Unseal(ctx, Credential{RecoveryKey: res.RecoveryKey}); err != nil {
		t.Fatal(err)
	}
	f.assertValuesOpen(t)
	if problem, _ := f.restartWithFile(t, writeKey(t, filepath.Join(dir, "new"), res.AutoUnsealKeys[0].FileContent, 0o600)); f.ctl.Sealed() {
		t.Fatalf("the new auto-unseal file left the node sealed: %q", problem)
	}
}

// TestQuorumIsSpentByAnyOperation guards a change that leaves the shares valid: the approval behind it
// must not carry a second change.
func TestQuorumIsSpentByAnyOperation(t *testing.T) {
	f := newFixture(t)
	shares := f.enableShares(t, 2, 2)
	ctx := context.Background()
	p, err := f.svc.StartSession(ctx, "admin")
	if err != nil {
		t.Fatal(err)
	}
	for _, sh := range shares {
		if _, err := f.svc.SubmitShare(ctx, sh); err != nil {
			t.Fatal(err)
		}
	}
	in := SettingsInput{Credential: Credential{SessionID: p.ID}, PeerHandover: core.PeerHandoverPairing, ResetWithoutPassphrase: core.ResetDisallowed}
	if _, err := f.svc.UpdateSettings(ctx, "admin", in); err != nil {
		t.Fatal(err)
	}
	in.ResetWithoutPassphrase = core.ResetAllowed
	if _, err := f.svc.UpdateSettings(ctx, "admin", in); !errors.Is(err, errNoSession) {
		t.Fatalf("a second change with one approval = %v, want %v", err, errNoSession)
	}
}
