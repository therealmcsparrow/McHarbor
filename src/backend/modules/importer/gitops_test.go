// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package importer

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	gitc "github.com/therealmcsparrow/mcharbor/core/contracts/gitops"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

// fakeGitOps records what the importer asks of the gitops contract.
type fakeGitOps struct {
	created []gitc.StackSource
	removed []string
	fail    error
}

func (f *fakeGitOps) CreateStackSource(_ context.Context, _ string, in gitc.StackSource) (*gitc.Linked, error) {
	if f.fail != nil {
		return nil, f.fail
	}
	f.created = append(f.created, in)
	l := &gitc.Linked{RepoID: "repo1"}
	if in.Password != "" {
		l.SecretID = "sec1"
	}
	return l, nil
}

func (f *fakeGitOps) RemoveStackSource(_ context.Context, stack string, _ gitc.Linked) error {
	f.removed = append(f.removed, stack)
	return nil
}

func gitStaged(ref string, creds bool, password string) *Staged {
	return &Staged{Kind: SourcePortainerBackup, Label: "b", Version: "2.21", Items: []StagedItem{
		{Kind: KindStack, SourceRef: "2", Name: "app", StackType: StackCompose, PortainerEndpoint: "1",
			Compose:     "services:\n  app:\n    image: nginx\n",
			Env:         "TZ=UTC\n",
			Git:         &GitSource{URL: "https://git.example/r.git", Branch: ref, Path: "stacks/app/compose.yaml", HasCredentials: creds, Username: "bob"},
			GitPassword: password},
	}}
}

// gitHarness scans a Git-backed Portainer stack, targets it at env1 and chooses GitOps.
func gitHarness(t *testing.T, st *Staged, creator *fakeGitOps) (*harness, *SessionDetail) {
	t.Helper()
	h := newHarness(t, st)
	h.auth[permGitManage], h.auth[permGitopsManage], h.auth[rbac.PermSecretsManageGlobal] = true, true, true
	if creator != nil {
		h.svc.d.GitOps = creator
	}
	d := h.scan(t, SourcePortainerBackup)
	env, mode := "env1", GitGitOps
	if err := h.svc.UpdateItem(context.Background(), "u1", d.ID, d.Items[0].ID, ItemUpdate{TargetEnvironmentID: &env, GitMode: &mode}); err != nil {
		t.Fatal(err)
	}
	d, err := h.svc.Get(context.Background(), "u1", d.ID, i18n.EN)
	if err != nil {
		t.Fatal(err)
	}
	return h, d
}

func findingCodes(it Item) string {
	var codes []string
	for _, f := range it.Findings {
		codes = append(codes, f.Code)
	}
	return strings.Join(codes, ",")
}

// TestGitOpsChoiceCreatesTheSourceThroughTheContract: the stack is created, its Git source goes
// through the contract with the staged login and a branch name, and the password is dropped from
// the staging row once applied.
func TestGitOpsChoiceCreatesTheSourceThroughTheContract(t *testing.T) {
	fake := &fakeGitOps{}
	h, d := gitHarness(t, gitStaged("refs/heads/main", true, "git-pw"), fake)
	it := d.Items[0]
	if !it.GitOpsAvailable || !it.HasPassword || it.State == StateBlocked {
		t.Fatalf("a staged login unblocks the choice: %+v %s", it, findingCodes(it))
	}
	raw, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "git-pw") {
		t.Fatal("the Git password must never be returned")
	}
	res, err := h.svc.Apply(context.Background(), "u1", d.ID, ApplyRequest{}, i18n.EN)
	if err != nil {
		t.Fatal(err)
	}
	r := res.Results[0]
	if !r.OK || r.GitRepo != "repo1" || len(r.Secrets) != 1 || r.Secrets[0] != "GIT_APP_CREDENTIAL" {
		t.Fatalf("apply: %+v", r)
	}
	if len(fake.created) != 1 {
		t.Fatalf("one source: %+v", fake.created)
	}
	got := fake.created[0]
	if got.StackName != "app" || got.URL != "https://git.example/r.git" || got.Branch != "main" || got.ComposePath != "stacks/app/compose.yaml" ||
		got.Username != "bob" || got.Password != "git-pw" || got.SecretName != "GIT_APP_CREDENTIAL" {
		t.Fatalf("source: %+v", got)
	}
	if _, ok := h.dep.created["app"]; !ok {
		t.Fatal("the stack must exist before it is linked")
	}
	stored, err := h.svc.d.Store.item(context.Background(), d.ID, it.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Secret != "" {
		t.Fatal("an applied item drops its staged Git password")
	}
}

// TestGitOpsChoiceBlocks: no creator, a tag ref, and a login without its password each block the
// item; supplying the password through the review clears the last.
func TestGitOpsChoiceBlocks(t *testing.T) {
	_, d := gitHarness(t, gitStaged("refs/heads/main", false, ""), nil)
	if !strings.Contains(findingCodes(d.Items[0]), "gitops_unavailable") || d.Items[0].GitOpsAvailable {
		t.Fatalf("without the gitops module: %s", findingCodes(d.Items[0]))
	}
	_, d = gitHarness(t, gitStaged("refs/tags/v1", false, ""), &fakeGitOps{})
	if !strings.Contains(findingCodes(d.Items[0]), "gitops_ref_not_branch") {
		t.Fatalf("a tag is not a branch: %s", findingCodes(d.Items[0]))
	}
	h, d := gitHarness(t, gitStaged("refs/heads/main", true, ""), &fakeGitOps{})
	if !strings.Contains(findingCodes(d.Items[0]), "git_password_needed") || d.Items[0].State != StateBlocked {
		t.Fatalf("a login without a password: %s", findingCodes(d.Items[0]))
	}
	pw := "typed"
	if err := h.svc.UpdateItem(context.Background(), "u1", d.ID, d.Items[0].ID, ItemUpdate{GitPassword: &pw}); err != nil {
		t.Fatal(err)
	}
	d, err := h.svc.Get(context.Background(), "u1", d.ID, i18n.EN)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(findingCodes(d.Items[0]), "git_password_needed") {
		t.Fatalf("a supplied password clears the finding: %s", findingCodes(d.Items[0]))
	}
}

// TestGitOpsApplyReChecksItsKeys: git.manage, gitops.manage and the vault keys are each checked at
// apply time and nothing is created or linked without them.
func TestGitOpsApplyReChecksItsKeys(t *testing.T) {
	for _, drop := range []rbac.Permission{permGitManage, permGitopsManage, rbac.PermSecretsManage, rbac.PermSecretsManageGlobal} {
		fake := &fakeGitOps{}
		h, d := gitHarness(t, gitStaged("refs/heads/main", true, "pw"), fake)
		h.auth[drop] = false
		res, err := h.svc.Apply(context.Background(), "u1", d.ID, ApplyRequest{}, i18n.EN)
		if err != nil {
			t.Fatal(err)
		}
		if res.Results[0].Code != string(ErrImporterItemForbidden) || len(fake.created) != 0 || len(h.dep.created) != 0 {
			t.Fatalf("without %s: %+v", drop, res.Results[0])
		}
	}
}

// TestGitOpsFailureRollsTheStackBack: a refused Git source discards the stack, and a failed env
// import afterwards also removes the source it linked.
func TestGitOpsFailureRollsTheStackBack(t *testing.T) {
	fake := &fakeGitOps{fail: errors.New("remote unreachable")}
	h, d := gitHarness(t, gitStaged("refs/heads/main", false, ""), fake)
	res, err := h.svc.Apply(context.Background(), "u1", d.ID, ApplyRequest{}, i18n.EN)
	if err != nil {
		t.Fatal(err)
	}
	if r := res.Results[0]; r.OK || r.Code != string(ErrImporterGitOpsFailed) || len(h.dep.created) != 0 || len(h.dep.discarded) != 1 {
		t.Fatalf("a refused source discards the stack: %+v", r)
	}
	fake2 := &fakeGitOps{}
	h2, d2 := gitHarness(t, gitStaged("refs/heads/main", false, ""), fake2)
	h2.env.fail = true
	res, err = h2.svc.Apply(context.Background(), "u1", d2.ID, ApplyRequest{}, i18n.EN)
	if err != nil {
		t.Fatal(err)
	}
	if r := res.Results[0]; r.Code != string(ErrImporterEnvImportFailed) || len(fake2.removed) != 1 || fake2.removed[0] != "app" || len(h2.dep.created) != 0 {
		t.Fatalf("a failed env import removes the Git source: %+v removed=%v", r, fake2.removed)
	}
}
