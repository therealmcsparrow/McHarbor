// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package instancebackup

import (
	"bytes"
	"errors"
	"strconv"
	"strings"
	"testing"

	core "github.com/therealmcsparrow/mcharbor/core/instancebackup"
	"github.com/therealmcsparrow/mcharbor/core/unseal"
)

const sealTestPassphrase = "correct horse battery staple"

func must[T any](t *testing.T) func(T, error) T {
	return func(v T, err error) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

// sealedRecord is the seal a sealed export carries, made with the real envelope code: opened by a
// passphrase, a recovery key or two of three shares, and holding a previous master.
func sealedRecord(t *testing.T, sealID string) (rec core.SealRecord, master, previous []byte, recovery string, shares []string) {
	t.Helper()
	key, env := must[[]byte](t), must[unseal.Envelope](t)
	master, previous = key(unseal.RandomKey()), key(unseal.RandomKey())
	rawRecovery, recovery, err := unseal.NewRecoveryKey()
	if err != nil {
		t.Fatal(err)
	}
	quorum := key(unseal.RandomKey())
	parts, err := unseal.SplitKey(quorum, 2, 3)
	if err != nil {
		t.Fatal(err)
	}
	var verifiers []string
	for _, p := range parts {
		shares = append(shares, must[string](t)(unseal.FormatShare(sealID, p)))
		verifiers = append(verifiers, unseal.ShareVerifier(sealID, p))
	}
	rec.Config = map[string]string{"seal_id": sealID, "master_check": must[string](t)(unseal.MasterCheck(master, sealID)),
		"share_threshold": strconv.Itoa(2), "share_verifiers": strings.Join(verifiers, ",")}
	for _, e := range []unseal.Envelope{
		env(unseal.NewPassphraseEnvelope(sealID, "e1", sealTestPassphrase, master)),
		env(unseal.SealEnvelope(sealID, "e2", unseal.KindRecovery, rawRecovery, master)),
		env(unseal.SealEnvelope(sealID, "e3", unseal.KindShamir, quorum, master)),
		env(unseal.SealPreviousMaster(sealID, "e4", master, previous)),
	} {
		rec.Envelopes = append(rec.Envelopes, map[string]string{"id": e.ID, "seal_id": e.SealID, "kind": string(e.Kind), "kdf": e.KDF, "salt": e.Salt, "wrapped": e.Wrapped})
	}
	return rec, master, previous, recovery, shares
}

// TestSealCredentialOpensARecordedSeal covers each credential an administrator may still have, and
// everything that must not open the seal.
func TestSealCredentialOpensARecordedSeal(t *testing.T) {
	rec, master, previous, recovery, shares := sealedRecord(t, "seal1")
	_, _, _, otherRecovery, otherShares := sealedRecord(t, "seal2")
	for name, tc := range map[string]struct {
		cred SealCredential
		want error // nil opens; errAny is any refusal
	}{
		"passphrase":            {cred: SealCredential{Passphrase: sealTestPassphrase}},
		"recovery key":          {cred: SealCredential{RecoveryKey: recovery}},
		"two shares":            {cred: SealCredential{Shares: []string{shares[2], shares[0]}}},
		"all shares":            {cred: SealCredential{Shares: shares}},
		"wrong passphrase":      {cred: SealCredential{Passphrase: "wrong horse battery staple"}, want: unseal.ErrEnvelopeOpen},
		"other recovery key":    {cred: SealCredential{RecoveryKey: otherRecovery}, want: unseal.ErrEnvelopeOpen},
		"one share":             {cred: SealCredential{Shares: shares[:1]}, want: unseal.ErrNotEnoughShares},
		"one share twice":       {cred: SealCredential{Shares: []string{shares[0], shares[0]}}, want: unseal.ErrNotEnoughShares},
		"shares of another set": {cred: SealCredential{Shares: otherShares}, want: unseal.ErrEnvelopeOpen},
		"two kinds":             {cred: SealCredential{Passphrase: sealTestPassphrase, RecoveryKey: recovery}, want: unseal.ErrEnvelopeOpen},
	} {
		t.Run(name, func(t *testing.T) {
			got, prev, err := tc.cred.Opener()(rec)
			if tc.want != nil {
				if !errors.Is(err, tc.want) || got != nil {
					t.Fatalf("opened = %v, %v; want %v", got != nil, err, tc.want)
				}
				return
			}
			if err != nil || !bytes.Equal(got, master) || !bytes.Equal(prev, previous) {
				t.Fatalf("Opener: err %v, master ok %v, previous ok %v", err, bytes.Equal(got, master), bytes.Equal(prev, previous))
			}
		})
	}
	// A record whose master check belongs to another master must not be trusted.
	rec.Config["master_check"] = strings.Repeat("0", 64)
	cred := SealCredential{RecoveryKey: recovery}
	if _, _, err := cred.Opener()(rec); !errors.Is(err, unseal.ErrEnvelopeOpen) {
		t.Fatalf("a wrong master check = %v, want ErrEnvelopeOpen", err)
	}
}

func TestSealCredentialValidation(t *testing.T) {
	for name, tc := range map[string]struct {
		cred *SealCredential
		want bool
	}{
		"none given":      {nil, true},
		"empty":           {&SealCredential{}, false},
		"passphrase":      {&SealCredential{Passphrase: "x"}, true},
		"two kinds":       {&SealCredential{Passphrase: "x", RecoveryKey: "y"}, false},
		"too many shares": {&SealCredential{Shares: make([]string, unseal.MaxShares+1)}, false},
	} {
		in := RestoreInput{Mode: core.ModeSelective, Categories: []string{core.CategorySettings}, Passphrase: "export-passphrase-1", SealCredential: tc.cred}
		if got := validRestoreInput(in) == ""; got != tc.want {
			t.Errorf("%s: valid = %v, want %v", name, got, tc.want)
		}
	}
}
