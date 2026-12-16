// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package git

import (
	"errors"
	"net/http"
	"testing"

	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
)

func TestGitRefusesReferenceTextAsCredential(t *testing.T) {
	f := newLinkFixture(t)
	text := "${secret:GIT_TOKEN}"

	_, err := f.svc.CreateRepo(f.ctx, "user1", CreateRepoInput{
		Name: "app", URL: "https://github.com/team/app.git", AuthType: "token", CredentialRef: text,
	})
	if !errors.Is(err, coresecrets.ErrReferenceText) {
		t.Fatalf("CreateRepo error = %v; want ErrReferenceText", err)
	}
	if code, status, ok := linkErrorStatus(err); !ok || code != ErrGitReferenceText || status != http.StatusBadRequest {
		t.Fatalf("linkErrorStatus = %q %d %v; want the reference_text code with a 400", code, status, ok)
	}

	repo := f.linkedRepo(t)
	for name, in := range map[string]UpdateRepoInput{
		"credential": {CredentialRef: &text},
		"api token":  {APIToken: &text},
		"passphrase": {SSHPassphrase: &text},
	} {
		if _, _, err := f.svc.UpdateRepo(f.ctx, "user1", repo.ID, in); !errors.Is(err, coresecrets.ErrReferenceText) {
			t.Fatalf("%s update error = %v; want ErrReferenceText", name, err)
		}
	}
	got, err := f.svc.RepoByID(f.ctx, repo.ID)
	if err != nil || got.CredentialRefLink == nil || got.CredentialRefLink.SecretID != f.secret.ID {
		t.Fatalf("a refused update disturbed the link: %+v %v", got, err)
	}
}
