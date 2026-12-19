// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package gitops

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

func doAs(r http.Handler, method, target, body string) *httptest.ResponseRecorder {
	req := withUser(httptest.NewRequest(method, target, strings.NewReader(body)))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func TestEditingAnOptedInStacksSourceNeedsStacksManage(t *testing.T) {
	r, ph := pushRouter(t)
	ph.stack(t, "web", "stacks/web/compose.yml", "", "main", true)
	ph.svc.AttachWritebackDeps(&fakeWritebackDeps{stackID: "id-web"})
	allowed := false
	ph.svc.SetStackPermission(func(context.Context, string, string, string) (bool, error) { return allowed, nil })
	const base = `{"repoId":"repo-1","branch":"main","composePath":"stacks/web/compose.yml"`

	for name, body := range map[string]string{
		"compose path": `{"repoId":"repo-1","branch":"main","composePath":"stacks/other/compose.yml"}`,
		"env path":     base + `,"envPath":".env"}`,
		"branch":       `{"repoId":"repo-1","branch":"release","composePath":"stacks/web/compose.yml"}`,
		"repository":   `{"repoId":"repo-2","branch":"main","composePath":"stacks/web/compose.yml"}`,
		"watch paths":  base + `,"watchPaths":["a/**"]}`,
		"toggle off":   base + `,"redeployOnPush":false}`,
	} {
		if rec := doAs(r, http.MethodPut, "/gitops/stacks/web/source", body); rec.Code != http.StatusForbidden {
			t.Errorf("%s without stacks.manage: %d %s, want 403", name, rec.Code, rec.Body)
		}
	}
	if rec := doAs(r, http.MethodDelete, "/gitops/stacks/web/source", ""); rec.Code != http.StatusForbidden {
		t.Errorf("unlinking without stacks.manage: %d, want 403", rec.Code)
	}
	if n := countRows(t, ph.db, `SELECT COUNT(*) FROM gitops_stack_sources WHERE compose_path = 'stacks/web/compose.yml' AND redeploy_on_push = 1`); n != 1 {
		t.Fatal("a refused edit changed the source")
	}
	// Re-saving what is already there, and the writeback mode, stay with the gitops key.
	if rec := doAs(r, http.MethodPut, "/gitops/stacks/web/source", base+`}`); rec.Code != http.StatusOK {
		t.Errorf("unchanged save: %d %s, want 200", rec.Code, rec.Body)
	}
	allowed = true
	if rec := doAs(r, http.MethodPut, "/gitops/stacks/web/source", `{"repoId":"repo-1","branch":"main","composePath":"stacks/other/compose.yml"}`); rec.Code != http.StatusOK {
		t.Errorf("edit with stacks.manage: %d %s, want 200", rec.Code, rec.Body)
	}
}

func TestEditingASourceThatIsNotOptedInStaysWithTheGitopsKey(t *testing.T) {
	r, ph := pushRouter(t)
	ph.stack(t, "web", "stacks/web/compose.yml", "", "main", false)
	ph.svc.AttachWritebackDeps(&fakeWritebackDeps{stackID: "id-web"})
	ph.svc.SetStackPermission(func(context.Context, string, string, string) (bool, error) { return false, nil })
	if rec := doAs(r, http.MethodPut, "/gitops/stacks/web/source", `{"repoId":"repo-1","branch":"main","composePath":"stacks/other/compose.yml"}`); rec.Code != http.StatusOK {
		t.Fatalf("edit of a stack that does not redeploy on push: %d %s, want 200", rec.Code, rec.Body)
	}
}

func TestChangingTheWebhookSecretNeedsStacksManageOnEveryOptedInStack(t *testing.T) {
	r, ph := pushRouter(t)
	ph.stack(t, "web", "stacks/web/compose.yml", "", "main", true)
	ph.stack(t, "db", "stacks/db/compose.yml", "", "main", true)
	mustExec(t, ph.db, `UPDATE stacks SET environment_id = 'env-2' WHERE name = 'db'`)
	var asked []string
	deny := map[string]bool{}
	ph.svc.SetStackPermission(func(_ context.Context, _, envID, stack string) (bool, error) {
		asked = append(asked, envID+"/"+stack)
		return !deny[stack], nil
	})

	deny["web"] = true
	if rec := doAs(r, http.MethodPost, "/gitops/repos/repo-1/webhook-secret", ""); rec.Code != http.StatusForbidden {
		t.Fatalf("rotate when one opted-in stack is out of reach: %d, want 403", rec.Code)
	}
	if rec := doAs(r, http.MethodDelete, "/gitops/repos/repo-1/webhook-secret", ""); rec.Code != http.StatusForbidden {
		t.Fatalf("remove when one opted-in stack is out of reach: %d, want 403", rec.Code)
	}
	if !slices.Contains(asked, "env-1/web") || !slices.Contains(asked, "env-2/db") {
		t.Fatalf("asked %v, want each stack on its own environment", asked)
	}
	deny["web"] = false
	if rec := doAs(r, http.MethodDelete, "/gitops/repos/repo-1/webhook-secret", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("remove with stacks.manage on every stack: %d, want 204", rec.Code)
	}
	// A repository with no opted-in stack is open to the gitops key alone, as before.
	mustExec(t, ph.db, `UPDATE gitops_stack_sources SET redeploy_on_push = 0`)
	deny["web"], deny["db"] = true, true
	if rec := doAs(r, http.MethodDelete, "/gitops/repos/repo-1/webhook-secret", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("remove with nothing opted in: %d, want 204", rec.Code)
	}
}

func TestReceivePushSkipsAStackThatAlreadyRunsTheCommit(t *testing.T) {
	h := newPushHarness(t)
	h.stack(t, "web", "stacks/web/compose.yml", "", "main", true)
	h.stack(t, "api", "stacks/web/api.yml", "", "main", true, "stacks/web/**")
	// web was written back at shaB, so McHarbor's own push must not redeploy it.
	mustExec(t, h.db, `UPDATE gitops_stack_sources SET last_commit = ? WHERE id = 'src-web'`, shaB)
	body := pushPayload(t, "refs/heads/main", shaA, shaB, nil, modified("stacks/web/compose.yml"))
	out, err := h.receive(t, githubHeaders(body, "s3cret", ""), body)
	if err != nil {
		t.Fatal(err)
	}
	res := h.results(t)
	if res["web"] != resultSkipped || res["api"] != resultOK {
		t.Fatalf("results = %v, want web skipped and api redeployed", res)
	}
	if got := h.red.called(); len(got) != 1 || !strings.HasPrefix(got[0], "api=") {
		t.Fatalf("redeploys = %v, want only api", got)
	}
	if len(out.Stacks) != 1 || out.Stacks[0] != "api" {
		t.Fatalf("stacks = %v", out.Stacks)
	}
	var msg string
	if err := h.db.QueryRow(`SELECT message FROM gitops_push_results WHERE stack_name = 'web'`).Scan(&msg); err != nil || msg != pushAlreadyThere {
		t.Fatalf("message = %q, %v", msg, err)
	}
}

func TestPushDiffRunsInTheBackgroundAndTheWebhookAnswers202(t *testing.T) {
	r, ph := pushRouter(t)
	ph.stack(t, "web", "stacks/web/compose.yml", "", "main", true)
	started, release := make(chan struct{}), make(chan struct{})
	ph.svc.setPushDiffer(func(context.Context, string, string, string, string, string) ([]string, error) {
		close(started)
		<-release
		return []string{"stacks/web/compose.yml"}, nil
	})
	t.Cleanup(func() {
		select {
		case <-release:
		default:
			close(release)
		}
	})
	many := make([]pushCommitJSON, forgeCommitCap)
	for i := range many {
		many[i] = modified("x.txt")
	}
	body := pushPayload(t, "refs/heads/main", shaA, shaB, nil, many...)
	answered := make(chan *httptest.ResponseRecorder, 1)
	go func() { answered <- doPush(r, "repo-1", githubHeaders(body, "s3cret", "bg-1"), body) }() // ends when the handler returns
	var rec *httptest.ResponseRecorder
	select {
	case rec = <-answered:
	case <-time.After(5 * time.Second):
		t.Fatal("the webhook waited for the diff instead of answering")
	}
	if rec.Code != http.StatusAccepted {
		t.Fatalf("webhook with a diff to take: %d %s, want 202 before the diff finishes", rec.Code, rec.Body)
	}
	<-started
	if got := ph.red.called(); len(got) != 0 {
		t.Fatalf("redeployed %v before the diff finished", got)
	}
	var status string
	if err := ph.db.QueryRow(`SELECT status FROM gitops_push_deliveries`).Scan(&status); err != nil || status != pushAccepted {
		t.Fatalf("delivery status = %q, %v", status, err)
	}
	close(release)
	if res := ph.results(t); res["web"] != resultOK {
		t.Fatalf("results = %v, want web redeployed once the diff finished", res)
	}
}

func TestPushAppliesTheEnvFileAndKeepsVaultLinks(t *testing.T) {
	h := newPushHarness(t)
	h.stack(t, "web", "stacks/web/compose.yml", "stacks/web/.env", "main", true)
	h.red.stored = map[string]string{"A": "1", "DB_PASSWORD": "${secret:db}", "KEEP": "x"}
	h.svc.setComposeFetcher(func(_ context.Context, req composeRequest) (string, error) {
		if req.ComposePath == "stacks/web/.env" {
			return "# env\nA=2\nexport NEW=\"hello\"\nDB_PASSWORD=plain\nMASKED=••••••••\n", nil
		}
		return "compose@" + shortSHA(req.Commit), nil
	})
	body := pushPayload(t, "refs/heads/main", shaA, shaB, nil, modified("stacks/web/.env"))
	if _, err := h.receive(t, githubHeaders(body, "s3cret", ""), body); err != nil {
		t.Fatal(err)
	}
	h.results(t)
	want := map[string]string{"A": "2", "NEW": "hello", "DB_PASSWORD": "${secret:db}", "KEEP": "x"}
	if len(h.red.envs) != 1 || fmt.Sprint(h.red.envs[0]) != fmt.Sprint(want) {
		t.Fatalf("stored variables = %v, want %v", h.red.envs, want)
	}
	var status, msg string
	if err := h.db.QueryRow(`SELECT status, message FROM gitops_push_results`).Scan(&status, &msg); err != nil {
		t.Fatal(err)
	}
	if status != resultOK || !strings.Contains(msg, "DB_PASSWORD (kept the vault link)") || !strings.Contains(msg, "MASKED (masked value in the file)") {
		t.Fatalf("status=%s message=%q, want the conflicts recorded on a succeeded result", status, msg)
	}

	// A push that leaves the env file alone does not touch the variables.
	h2 := newPushHarness(t)
	h2.stack(t, "web", "stacks/web/compose.yml", "stacks/web/.env", "main", true)
	body2 := pushPayload(t, "refs/heads/main", shaA, shaB, nil, modified("stacks/web/compose.yml"))
	if _, err := h2.receive(t, githubHeaders(body2, "s3cret", ""), body2); err != nil {
		t.Fatal(err)
	}
	h2.results(t)
	if len(h2.red.envs) != 1 || h2.red.envs[0] != nil {
		t.Fatalf("variables = %v, want nil (left alone)", h2.red.envs)
	}
}

func TestParseAndMergeGitEnv(t *testing.T) {
	got := parseEnvFile("A=1\r\n# c\n\nexport B = 'two'\nC=\"3\"\nbad line\n1X=no\nD=a=b\n")
	want := map[string]string{"A": "1", "B": "two", "C": "3", "D": "a=b"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("parsed = %v, want %v", got, want)
	}
	merged, conflicts := mergeGitEnv(map[string]string{"S": "${secret:s}", "T": "old", "U": "keep"}, map[string]string{"S": "plain", "T": "new", "N": "added"}, nil)
	if fmt.Sprint(merged) != fmt.Sprint(map[string]string{"S": "${secret:s}", "T": "new", "U": "keep", "N": "added"}) {
		t.Fatalf("merged = %v", merged)
	}
	if len(conflicts) != 1 || !strings.HasPrefix(conflicts[0], "S ") {
		t.Fatalf("conflicts = %v", conflicts)
	}
	// Writing the same link back is not a conflict.
	if _, c := mergeGitEnv(map[string]string{"S": "${secret:s}"}, map[string]string{"S": "${secret:s}"}, nil); len(c) != 0 {
		t.Fatalf("an unchanged link reported %v", c)
	}
}

// breakSecondResult makes recording the result of stack "web" fail, after "db" (listed first) was queued.
func breakSecondResult(t *testing.T, h *pushHarness) {
	t.Helper()
	h.stack(t, "db", "stacks/db/compose.yml", "", "main", true)
	h.stack(t, "web", "stacks/web/compose.yml", "", "main", true)
	mustExec(t, h.db, `CREATE TRIGGER break_web BEFORE INSERT ON gitops_push_results WHEN NEW.stack_name = 'web'
		BEGIN SELECT RAISE(ABORT, 'results table is read only'); END`)
}

func requireFailedDelivery(t *testing.T, h *pushHarness) {
	t.Helper()
	var status, note string
	if err := h.db.QueryRow(`SELECT status, note FROM gitops_push_deliveries`).Scan(&status, &note); err != nil {
		t.Fatal(err)
	}
	if status != pushFailed || !strings.HasPrefix(note, noteDispatchFailed+": ") || !strings.Contains(note, "results table is read only") {
		t.Fatalf("delivery status=%q note=%q, want failed with the reason", status, note)
	}
	var dbStatus, msg string
	if err := h.db.QueryRow(`SELECT status, message FROM gitops_push_results WHERE stack_name = 'db'`).Scan(&dbStatus, &msg); err != nil {
		t.Fatal(err)
	}
	if dbStatus != resultFailed || !strings.Contains(msg, "could not be dispatched") {
		t.Fatalf("queued result status=%q message=%q, want it failed rather than waiting forever", dbStatus, msg)
	}
	if got := h.red.called(); len(got) != 0 {
		t.Fatalf("a failed dispatch redeployed %v", got)
	}
}

func TestADispatchThatBreaksInTheBackgroundMarksTheDeliveryFailed(t *testing.T) {
	h := newPushHarness(t)
	breakSecondResult(t, h)
	h.svc.setPushDiffer(func(context.Context, string, string, string, string, string) ([]string, error) {
		return []string{"stacks/db/compose.yml", "stacks/web/compose.yml"}, nil
	})
	many := make([]pushCommitJSON, forgeCommitCap)
	for i := range many {
		many[i] = modified("x.txt")
	}
	body := pushPayload(t, "refs/heads/main", shaA, shaB, nil, many...)
	if _, err := h.receive(t, githubHeaders(body, "s3cret", ""), body); err != nil {
		t.Fatalf("the webhook already answered when the dispatch broke: %v", err)
	}
	h.svc.waitBackground()
	requireFailedDelivery(t, h)
}

func TestADispatchThatBreaksInTheRequestMarksTheDeliveryFailed(t *testing.T) {
	h := newPushHarness(t)
	breakSecondResult(t, h)
	body := pushPayload(t, "refs/heads/main", shaA, shaB, nil, modified("stacks/db/compose.yml", "stacks/web/compose.yml"))
	if _, err := h.receive(t, githubHeaders(body, "s3cret", "first"), body); err == nil {
		t.Fatal("a broken dispatch reported success")
	}
	requireFailedDelivery(t, h)

	// A failed delivery did not deploy anything, so the forge's redelivery of the same push is not a replay.
	mustExec(t, h.db, `DROP TRIGGER break_web`)
	if _, err := h.receive(t, githubHeaders(body, "s3cret", "second"), body); err != nil {
		t.Fatalf("redelivery after the cause was fixed: %v", err)
	}
	if res := h.results(t); res["web"] != resultOK {
		t.Fatalf("results = %v, want web redeployed by the redelivery", res)
	}
}

func TestAVaultReferenceFromTheRepositoryIsNeverStored(t *testing.T) {
	merged, conflicts := mergeGitEnv(map[string]string{"A": "1", "S": "${secret:s}"},
		map[string]string{"LEAK": "${secret:PROD_DB_PASSWORD}", "MIX": "x-${secret:other}-y", "S": "${secret:s}", "A": "2"}, nil)
	if _, ok := merged["LEAK"]; ok {
		t.Fatalf("a vault reference chosen by whoever pushed was stored: %v", merged)
	}
	if _, ok := merged["MIX"]; ok {
		t.Fatalf("a value containing a vault reference was stored: %v", merged)
	}
	if merged["S"] != "${secret:s}" || merged["A"] != "2" {
		t.Fatalf("merged = %v, want the existing link kept and ordinary values applied", merged)
	}
	joined := strings.Join(conflicts, "; ")
	for _, want := range []string{"LEAK (vault reference from the repository ignored: link it in McHarbor)", "MIX (vault reference from the repository ignored"} {
		if !strings.Contains(joined, want) {
			t.Errorf("conflicts %q lack %q", joined, want)
		}
	}
	if len(conflicts) != 2 {
		t.Errorf("conflicts = %v, want only the two new references", conflicts)
	}
}

// TestPushAuditsTheLinksItRecorded: the links a push's save recorded are audited as gitops, naming
// the stack, the commit and who last saved the Git source; a push that linked nothing adds no row.
func TestPushAuditsTheLinksItRecorded(t *testing.T) {
	h := newPushHarness(t)
	h.stack(t, "web", "stacks/web/compose.yml", "stacks/web/.env", "main", true)
	mustExec(t, h.db, `UPDATE gitops_stack_sources SET updated_by = 'alice' WHERE stack_id = 'id-web'`)
	h.svc.SetAudit(audit.NewLogger(h.db, ""))
	job := pushJob{src: StackSource{StackID: "id-web"}, stackName: "web", envID: "env-1", after: shaB}
	ctx, links := secrets.CollectLinks(context.Background())
	h.svc.auditPushLinks(ctx, job, links)
	links.Add("DB=PROD_DB_PASSWORD")
	h.svc.auditPushLinks(ctx, job, links)
	var n int
	var user, details string
	if err := h.db.QueryRow(`SELECT COUNT(*), MAX(username), MAX(details) FROM audit_logs WHERE action = 'gitops.push.secrets_linked'`).Scan(&n, &user, &details); err != nil {
		t.Fatal(err)
	}
	if n != 1 || user != "gitops" || !strings.Contains(details, "secrets_linked=DB=PROD_DB_PASSWORD") ||
		!strings.Contains(details, "commit="+shaB) || !strings.Contains(details, "source_updated_by=alice") {
		t.Fatalf("audit rows = %d, user %q, details %q", n, user, details)
	}
}

// TestPushStoresAnAllowListedReferenceFromTheEnvFile: a reference to a secret on the stack's
// allow-list is stored and handed to the save with the list, which records it as a link (the stacks
// side is TestPushRecordsOnlyAllowListedReferences); an unlisted one refuses the whole push.
func TestPushStoresAnAllowListedReferenceFromTheEnvFile(t *testing.T) {
	h := newPushHarness(t)
	h.stack(t, "web", "stacks/web/compose.yml", "stacks/web/.env", "main", true)
	listSecrets(t, h.db, "web", "PROD_DB_PASSWORD")
	h.red.stored = map[string]string{"A": "1"}
	h.svc.setComposeFetcher(func(_ context.Context, req composeRequest) (string, error) {
		if req.ComposePath == "stacks/web/.env" {
			return "A=2\nDB=${secret:PROD_DB_PASSWORD}\n", nil
		}
		return "compose", nil
	})
	body := pushPayload(t, "refs/heads/main", shaA, shaB, nil, modified("stacks/web/.env"))
	if _, err := h.receive(t, githubHeaders(body, "s3cret", ""), body); err != nil {
		t.Fatal(err)
	}
	if res := h.results(t); res["web"] != resultOK {
		t.Fatalf("results = %v, want the listed reference pushed", res)
	}
	want := map[string]string{"A": "2", "DB": "${secret:PROD_DB_PASSWORD}"}
	if len(h.red.envs) != 1 || fmt.Sprint(h.red.envs[0]) != fmt.Sprint(want) {
		t.Fatalf("stored variables = %v, want %v", h.red.envs, want)
	}
	if len(h.red.allowed) != 1 || fmt.Sprint(h.red.allowed[0]) != "[PROD_DB_PASSWORD]" {
		t.Fatalf("allow-list handed to the save = %v", h.red.allowed)
	}

	h2 := newPushHarness(t)
	h2.stack(t, "web", "stacks/web/compose.yml", "stacks/web/.env", "main", true)
	listSecrets(t, h2.db, "web", "PROD_DB_PASSWORD")
	h2.red.stored = map[string]string{"A": "1"}
	h2.svc.setComposeFetcher(func(_ context.Context, req composeRequest) (string, error) {
		if req.ComposePath == "stacks/web/.env" {
			return "A=2\nLEAK=${secret:OTHER_DB}\n", nil
		}
		return "compose", nil
	})
	if _, err := h2.receive(t, githubHeaders(body, "s3cret", ""), body); err != nil {
		t.Fatal(err)
	}
	if res := h2.results(t); res["web"] != resultFailed || len(h2.red.envs) != 0 {
		t.Fatalf("results = %v, saves = %v, want an unlisted reference refused before anything is saved", res, h2.red.envs)
	}
}

func TestUnlinkingFailsClosedWhenTheSourceCannotBeRead(t *testing.T) {
	r, ph := pushRouter(t)
	ph.stack(t, "web", "stacks/web/compose.yml", "", "main", true)
	// No writeback deps attached: reading the source fails with something other than "not linked".
	ph.svc.SetStackPermission(func(context.Context, string, string, string) (bool, error) { return false, nil })
	if rec := doAs(r, http.MethodDelete, "/gitops/stacks/web/source", ""); rec.Code != http.StatusForbidden {
		t.Fatalf("unlink with an unreadable source and no stacks.manage: %d %s, want 403", rec.Code, rec.Body)
	}
	// A stack that is simply not linked is not an unknown: the gitops key is enough there.
	ph.svc.AttachWritebackDeps(&fakeWritebackDeps{stackID: "id-web"})
	mustExec(t, ph.db, `DELETE FROM gitops_stack_sources`)
	if rec := doAs(r, http.MethodDelete, "/gitops/stacks/web/source", ""); rec.Code == http.StatusForbidden {
		t.Fatalf("unlink of a stack that is not linked asked for stacks.manage: %d", rec.Code)
	}
}

func TestTwoIdenticalDeliveriesCannotBothBeRecorded(t *testing.T) {
	h := newPushHarness(t)
	h.stack(t, "web", "stacks/web/compose.yml", "", "main", true)
	ev := PushEvent{Forge: forgeGitHub, Ref: "refs/heads/main", Branch: "main", Before: shaA, After: shaB}
	if err := h.svc.insertPushDelivery(t.Context(), "row-1", "id-1", "repo-1", ev, pushAccepted, "", "2026-12-18T10:00:00Z"); err != nil {
		t.Fatal(err)
	}
	// Past the pre-check, as a simultaneous second request would be: the index refuses it.
	if err := h.svc.insertPushDelivery(t.Context(), "row-2", "id-2", "repo-1", ev, pushAccepted, "", "2026-12-18T10:00:00Z"); !errors.Is(err, ErrPushReplay) {
		t.Fatalf("second insert = %v, want ErrPushReplay from the unique index", err)
	}
	// Ignored events share no commit, and the same commit on another ref is another push.
	ping := PushEvent{Forge: forgeGitHub}
	for i := range 2 {
		if err := h.svc.insertPushDelivery(t.Context(), fmt.Sprintf("ping-%d", i), fmt.Sprintf("p-%d", i), "repo-1", ping, pushIgnored, "ping", "2026-12-18T10:00:00Z"); err != nil {
			t.Fatalf("ignored delivery %d: %v", i, err)
		}
	}
	other := ev
	other.Ref = "refs/heads/dev"
	if err := h.svc.insertPushDelivery(t.Context(), "row-3", "id-3", "repo-1", other, pushAccepted, "", "2026-12-18T10:00:00Z"); err != nil {
		t.Fatalf("same commit on another ref: %v", err)
	}
}

func TestSimultaneousIdenticalPushesRedeployOnce(t *testing.T) {
	h := newPushHarness(t)
	h.stack(t, "web", "stacks/web/compose.yml", "", "main", true)
	body := pushPayload(t, "refs/heads/main", shaA, shaB, nil, modified("stacks/web/compose.yml"))
	const n = 8
	errs := make(chan error, n)
	var start sync.WaitGroup
	start.Add(1)
	for i := range n {
		go func() { // ends when its ReceivePush returns
			start.Wait()
			_, err := h.receive(t, githubHeaders(body, "s3cret", fmt.Sprintf("race-%d", i)), body)
			errs <- err
		}()
	}
	start.Done()
	accepted := 0
	for range n {
		err := <-errs
		switch {
		case err == nil:
			accepted++
		case !errors.Is(err, ErrPushReplay):
			t.Errorf("unexpected error: %v", err)
		}
	}
	h.results(t)
	if accepted != 1 || len(h.red.called()) != 1 {
		t.Fatalf("accepted=%d redeploys=%v, want exactly one", accepted, h.red.called())
	}
}

func TestPushNeverDeploysACommitOlderThanTheOneTheStackRuns(t *testing.T) {
	h := newPushHarness(t)
	h.stack(t, "web", "stacks/web/compose.yml", "", "main", true)
	mustExec(t, h.db, `UPDATE gitops_stack_sources SET last_commit = ?`, shaC)
	older := true
	var asked [][2]string
	h.svc.setPushAncestry(func(_ context.Context, repo, branch, candidate, descendant, _ string) (bool, error) {
		asked = append(asked, [2]string{candidate, descendant})
		if repo != "repo-1" || branch != "main" {
			t.Errorf("ancestry asked for %s/%s", repo, branch)
		}
		return older, nil
	})
	body := pushPayload(t, "refs/heads/main", shaA, shaB, nil, modified("stacks/web/compose.yml"))
	if _, err := h.receive(t, githubHeaders(body, "s3cret", ""), body); err != nil {
		t.Fatal(err)
	}
	if res := h.results(t); res["web"] != resultSkipped {
		t.Fatalf("results = %v, want the older push skipped", res)
	}
	if len(h.red.called()) != 0 {
		t.Fatal("an older commit was deployed over a newer one")
	}
	if len(asked) != 1 || asked[0] != [2]string{shaB, shaC} {
		t.Fatalf("ancestry asked %v, want (pushed, running)", asked)
	}
	var last, msg string
	if err := h.db.QueryRow(`SELECT g.last_commit, r.message FROM gitops_stack_sources g, gitops_push_results r`).Scan(&last, &msg); err != nil {
		t.Fatal(err)
	}
	if last != shaC || msg != outOfOrderMessage {
		t.Fatalf("last=%s message=%q", last, msg)
	}

	// A push that is not behind the running commit deploys, and so does one the check cannot answer.
	older = false
	next := pushPayload(t, "refs/heads/main", shaA, strings.Repeat("4", 40), nil, modified("stacks/web/compose.yml"))
	if _, err := h.receive(t, githubHeaders(next, "s3cret", ""), next); err != nil {
		t.Fatal(err)
	}
	h.results(t)
	if len(h.red.called()) != 1 {
		t.Fatalf("a newer push was not deployed: %v", h.red.called())
	}
	h.svc.setPushAncestry(func(context.Context, string, string, string, string, string) (bool, error) {
		return false, errors.New("fetch refused")
	})
	last5 := pushPayload(t, "refs/heads/main", shaA, strings.Repeat("5", 40), nil, modified("stacks/web/compose.yml"))
	if _, err := h.receive(t, githubHeaders(last5, "s3cret", ""), last5); err != nil {
		t.Fatal(err)
	}
	h.results(t)
	if len(h.red.called()) != 2 {
		t.Fatalf("an unanswerable ancestry check blocked the deploy: %v", h.red.called())
	}
}

func TestAncestorAtAnswersFromRealHistory(t *testing.T) {
	bare, first := bareRemote(t)
	second := pushChange(t, bare, first, "other/readme.md", "hi", "second")
	dir := func() string { return t.TempDir() + "/scratch" }
	got, err := ancestorAt(t.Context(), dir(), bare, nil, wbBranch, first, second, defaultCheckoutLimits())
	if err != nil || !got {
		t.Fatalf("first is an ancestor of second: %v, %v", got, err)
	}
	if got, err := ancestorAt(t.Context(), dir(), bare, nil, wbBranch, second, first, defaultCheckoutLimits()); err != nil || got {
		t.Fatalf("second is not an ancestor of first: %v, %v", got, err)
	}
	if got, err := ancestorAt(t.Context(), dir(), bare, nil, wbBranch, second, second, defaultCheckoutLimits()); err != nil || got {
		t.Fatalf("a commit is not its own ancestor: %v, %v", got, err)
	}
	if got, err := ancestorAt(t.Context(), dir(), bare, nil, wbBranch, strings.Repeat("9", 40), second, defaultCheckoutLimits()); err != nil || got {
		t.Fatalf("a commit outside the history reads as no answer: %v, %v", got, err)
	}
}

func TestRedeployOnPushCannotBeSwitchedOnForAStackThatRunsMcHarbor(t *testing.T) {
	r, ph := pushRouter(t)
	ph.stack(t, "web", "stacks/web/compose.yml", "", "main", false)
	ph.svc.AttachWritebackDeps(&fakeWritebackDeps{stackID: "id-web"})
	ph.svc.SetStackPermission(func(context.Context, string, string, string) (bool, error) { return true, nil })
	ph.red.self = true
	const on = `{"repoId":"repo-1","branch":"main","composePath":"stacks/web/compose.yml","redeployOnPush":true}`
	rec := doAs(r, http.MethodPut, "/gitops/stacks/web/source", on)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), string(ErrGitopsPushSelfTarget)) {
		t.Fatalf("self-targeting stack: %d %s, want 400 with %s", rec.Code, rec.Body, ErrGitopsPushSelfTarget)
	}
	if n := countRows(t, ph.db, `SELECT COUNT(*) FROM gitops_stack_sources WHERE redeploy_on_push = 1`); n != 0 {
		t.Fatal("the refused toggle was stored")
	}
	ph.red.self = false
	if rec := doAs(r, http.MethodPut, "/gitops/stacks/web/source", on); rec.Code != http.StatusOK {
		t.Fatalf("an ordinary stack: %d %s, want 200", rec.Code, rec.Body)
	}
	// Switching off, or saving a stack that already redeploys, does not ask again.
	ph.red.self = true
	if rec := doAs(r, http.MethodPut, "/gitops/stacks/web/source", on); rec.Code != http.StatusOK {
		t.Fatalf("re-saving an opted-in stack: %d %s, want 200", rec.Code, rec.Body)
	}
}

func TestRedeployOnPushIsRefusedWithoutTheStacksSeam(t *testing.T) {
	ph := newPushHarness(t)
	ph.stack(t, "web", "stacks/web/compose.yml", "", "main", false)
	ph.svc.AttachWritebackDeps(&fakeWritebackDeps{stackID: "id-web"})
	ph.svc.AttachPushRedeployer(nil)
	on := true
	_, err := ph.svc.SetStackSource(t.Context(), "web", "u1", StackSourceInput{RepoID: "repo-1", Branch: "main", ComposePath: "stacks/web/compose.yml", RedeployOnPush: &on})
	if !errors.Is(err, ErrPushUnavailable) {
		t.Fatalf("no seam = %v, want ErrPushUnavailable (it cannot tell whether the stack runs McHarbor)", err)
	}
}

func TestStackSourceReportsTheLastPushRedeploy(t *testing.T) {
	h := newPushHarness(t)
	h.stack(t, "web", "stacks/web/compose.yml", "", "main", true)
	h.svc.AttachWritebackDeps(&fakeWritebackDeps{stackID: "id-web"})
	if src, err := h.svc.StackSourceFor(t.Context(), "web"); err != nil || src.LastPush != nil {
		t.Fatalf("before any push: %+v, %v", src, err)
	}
	h.red.err = errors.New("the new files were saved but not deployed: boom")
	body := pushPayload(t, "refs/heads/main", shaA, shaB, nil, modified("stacks/web/compose.yml"))
	if _, err := h.receive(t, githubHeaders(body, "s3cret", ""), body); err != nil {
		t.Fatal(err)
	}
	h.results(t)
	src, err := h.svc.StackSourceFor(t.Context(), "web")
	if err != nil || src.LastPush == nil || src.LastPush.Status != resultFailed || src.LastPush.Commit != shaB ||
		!strings.Contains(src.LastPush.Message, "saved but not deployed") {
		t.Fatalf("last push = %+v, %v", src.LastPush, err)
	}
}
