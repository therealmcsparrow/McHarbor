// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package git

import (
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/encryption"
)

// TestPastedCiphertextCredentialNeverOpensAsAnotherRepos: an operator who copies another repository's
// stored credential ciphertext into this repository's credential field gets that text sent as the
// credential, never the other repository's token, because an update seals whatever it is given.
func TestPastedCiphertextCredentialNeverOpensAsAnotherRepos(t *testing.T) {
	f := newLinkFixture(t)
	var keys []encryption.WrappedKey
	for _, kind := range []encryption.KeyKind{encryption.KindData, encryption.KindHMAC} {
		kid, wrapped, raw, err := f.svc.enc.WrapNewKey(kind)
		if err != nil {
			t.Fatal(err)
		}
		clear(raw)
		keys = append(keys, encryption.WrappedKey{Kid: kid, Kind: kind, Wrapped: wrapped, State: encryption.StateActive})
	}
	if err := f.svc.enc.LoadRing(keys); err != nil {
		t.Fatal(err)
	}
	victim, err := f.svc.CreateRepo(f.ctx, "user1", CreateRepoInput{Name: "victim", URL: "https://github.com/team/victim.git", AuthType: "token", CredentialRef: "victim-token"})
	if err != nil {
		t.Fatal(err)
	}
	mine, err := f.svc.CreateRepo(f.ctx, "user1", CreateRepoInput{Name: "mine", URL: "https://github.com/team/mine.git", AuthType: "token", CredentialRef: "my-token"})
	if err != nil {
		t.Fatal(err)
	}
	var stolen string
	if err := f.svc.db.QueryRowContext(f.ctx, `SELECT credential_ref FROM git_repos WHERE id = ?`, victim.ID).Scan(&stolen); err != nil {
		t.Fatal(err)
	}
	if _, format := encryption.KidOf(stolen); format != "v2" {
		t.Fatalf("the victim's credential is %q, want v2", format)
	}
	if _, _, err := f.svc.UpdateRepo(f.ctx, "user1", mine.ID, UpdateRepoInput{CredentialRef: &stolen}); err != nil {
		t.Fatalf("update: %v", err)
	}
	got, err := f.svc.credentialFor(f.ctx, mine.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got == "victim-token" || strings.Contains(got, "victim") {
		t.Fatal("the pasted ciphertext opened as the other repository's credential")
	}
	if got != stolen {
		t.Fatalf("credential = %q; want the pasted text itself", got)
	}
}
