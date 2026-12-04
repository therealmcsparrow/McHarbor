// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package gitops

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/i18n"
)

// TestWritebackRefusalsHaveDedicatedCodes guards the errors.Is mapping: a link/.git path and a
// would-leak-secret compose each answer with their own code, not the generic failure.
func TestWritebackRefusalsHaveDedicatedCodes(t *testing.T) {
	cases := []struct {
		err  error
		code i18n.MsgCode
	}{
		{fmt.Errorf("%w: deploy/compose.yml", ErrWritebackUnsafePath), ErrGitopsWritebackUnsafePath},
		{fmt.Errorf("%w (fields x)", ErrWritebackCredential), ErrGitopsWritebackLeakGuard},
	}
	for _, c := range cases {
		rec := httptest.NewRecorder()
		writeWritebackError(rec, httptest.NewRequest(http.MethodPost, "/", nil), c.err, ErrGitopsWritebackFailed)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), string(c.code)) {
			t.Errorf("%v: status %d body %s, want code %s", c.err, rec.Code, rec.Body.String(), c.code)
		}
	}
	for _, lang := range []i18n.Lang{i18n.EN, i18n.NL, i18n.DE, i18n.ES, i18n.FR, i18n.PT} {
		for _, code := range []i18n.MsgCode{ErrGitopsWritebackUnsafePath, ErrGitopsWritebackLeakGuard} {
			if got := i18n.T(lang, code); got == string(code) || got == "" {
				t.Errorf("%s has no translation for %s", lang, code)
			}
		}
	}
}

// TestWritebackAuthorIsBoundToTheUsername: a profile email that names someone else never
// becomes the commit author, and McHarbor stays the committer.
func TestWritebackAuthorIsBoundToTheUsername(t *testing.T) {
	bare, _ := bareRemote(t)
	svc, _, _ := newWritebackService(t, bare, WritebackBranch)
	spoof := WritebackAuthor{Username: "ada", Name: "Ada", Email: "torvalds@kernel.org"}
	res, err := svc.Writeback(context.Background(), "web", spoof, WritebackInput{})
	if err != nil {
		t.Fatal(err)
	}
	c := commitIn(t, bare, res.Commit)
	if c.Author.Email != "ada@users.mcharbor.invalid" {
		t.Fatalf("author email = %s, want the username identity", c.Author.Email)
	}
	if c.Committer.Name != committerName || c.Committer.Email != committerEmail {
		t.Fatalf("committer = %s <%s>, want McHarbor", c.Committer.Name, c.Committer.Email)
	}
}
