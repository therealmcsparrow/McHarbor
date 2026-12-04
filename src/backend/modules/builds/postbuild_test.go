// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package builds

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

func webhookFixture(t *testing.T) (*Handler, *Definition, string) {
	t.Helper()
	svc, _ := newTestService(t)
	enc, err := encryption.New(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	svc.enc = enc
	ctx := context.Background()
	if _, err := svc.FlagBuilder(ctx, "env-builder", "admin"); err != nil {
		t.Fatal(err)
	}
	d, err := svc.Create(ctx, validInput(), "u-admin", "admin")
	if err != nil {
		t.Fatal(err)
	}
	secret, err := svc.GenerateWebhookSecret(ctx, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	return NewHandler(&router.AppDeps{Logger: svc.logger}, svc), d, secret
}

func deliver(h *Handler, id, secret, body string, hdr map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/webhooks/builds/"+id, strings.NewReader(body))
	req.Header.Set("X-Hub-Signature-256", sign(secret, []byte(body)))
	req.Header.Set("X-GitHub-Event", "ping")
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rc := chi.NewRouteContext()
	rc.URLParams.Add("id", id)
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rc))
	w := httptest.NewRecorder()
	h.HandleWebhook(w, req)
	return w
}

func TestWebhookRefusesAReplayedDelivery(t *testing.T) {
	h, d, secret := webhookFixture(t)
	hdr := map[string]string{"X-GitHub-Delivery": "abc-123"}
	if w := deliver(h, d.ID, secret, `{"zen":"one"}`, hdr); w.Code != http.StatusOK {
		t.Fatalf("first delivery: %d %s", w.Code, w.Body)
	}
	w := deliver(h, d.ID, secret, `{"zen":"one"}`, hdr)
	if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), string(ErrBuildWebhookReplay)) {
		t.Fatalf("replay answered %d %s, want 409 %s", w.Code, w.Body, ErrBuildWebhookReplay)
	}
	if w := deliver(h, d.ID, secret, `{"zen":"two"}`, map[string]string{"X-GitHub-Delivery": "def-456"}); w.Code != http.StatusOK {
		t.Fatalf("a fresh delivery was refused: %d %s", w.Code, w.Body)
	}
}

func TestWebhookReplayWithoutTheIDHeaderIsStillRefused(t *testing.T) {
	h, d, secret := webhookFixture(t)
	if w := deliver(h, d.ID, secret, `{"zen":"x"}`, map[string]string{"X-GitHub-Delivery": "id-1"}); w.Code != http.StatusOK {
		t.Fatalf("first delivery: %d", w.Code)
	}
	if w := deliver(h, d.ID, secret, `{"zen":"x"}`, nil); w.Code != http.StatusConflict {
		t.Fatalf("a replay that stripped the unsigned header answered %d, want 409", w.Code)
	}
}

func TestDeliveriesArePrunedAfterADay(t *testing.T) {
	svc, db := newTestService(t)
	ctx := context.Background()
	if _, err := svc.FlagBuilder(ctx, "env-builder", "admin"); err != nil {
		t.Fatal(err)
	}
	d, err := svc.Create(ctx, validInput(), "u-admin", "admin")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.store.recordDelivery(ctx, d.ID, []string{"id:old"}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE build_webhook_deliveries SET created_at = '2020-01-01T00:00:00Z'`); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.store.recordDelivery(ctx, d.ID, []string{"id:new"}); err != nil {
		t.Fatal(err)
	}
	n, err := svc.store.pruneDeliveries(ctx)
	if err != nil || n != 1 {
		t.Fatalf("pruned %d, %v; want exactly the old row", n, err)
	}
	if fresh, err := svc.store.recordDelivery(ctx, d.ID, []string{"id:old"}); err != nil || !fresh {
		t.Fatalf("a pruned id should be accepted again (fresh %v, err %v)", fresh, err)
	}
}

func TestPushSHAPinsTheBuild(t *testing.T) {
	sha := strings.Repeat("a1", 20)
	if got := pushSHA([]byte(`{"ref":"refs/heads/main","after":"` + sha + `"}`)); got != sha {
		t.Fatalf("GitHub/Gitea after = %q", got)
	}
	if got := pushSHA([]byte(`{"checkout_sha":"` + strings.ToUpper(sha) + `"}`)); got != sha {
		t.Fatalf("GitLab checkout_sha = %q", got)
	}
	for name, body := range map[string]string{
		"branch deletion": `{"after":"` + strings.Repeat("0", 40) + `"}`,
		"not a sha":       `{"after":"main"}`,
		"no payload":      ``,
		"not json":        `nope`,
	} {
		if got := pushSHA([]byte(body)); got != "" {
			t.Errorf("%s pinned %q", name, got)
		}
	}
	d := &storedDefinition{Definition: Definition{Ref: "main"}}
	if fetchRefFor(d) != "main" {
		t.Fatal("an unpinned build must fetch the ref")
	}
	d.pinSHA = sha
	if fetchRefFor(d) != sha {
		t.Fatal("a pinned build must fetch the pushed commit, not the ref head")
	}
}

type fakeRedeployer struct {
	refs      []StackRef
	denied    map[string]bool
	redeploys []string
	checked   []string
	failOn    string
}

func (f *fakeRedeployer) StacksUsingImage(context.Context, string) ([]StackRef, error) {
	return f.refs, nil
}

func (f *fakeRedeployer) CanRedeploy(_ context.Context, user string, ref StackRef) (bool, error) {
	f.checked = append(f.checked, user+"@"+ref.Name)
	return !f.denied[ref.Name], nil
}

func (f *fakeRedeployer) Redeploy(_ context.Context, ref StackRef) error {
	if ref.Name == f.failOn {
		return errors.New("compose up failed")
	}
	f.redeploys = append(f.redeploys, ref.Name)
	return nil
}

type fakeSBOM struct{ err error }

func (f fakeSBOM) GenerateSBOM(context.Context, string, string) (string, error) {
	return "sbom1", f.err
}

func TestRedeployRechecksStacksManageForTheCreator(t *testing.T) {
	svc, _ := newTestService(t)
	fake := &fakeRedeployer{
		refs:   []StackRef{{EnvironmentID: "env-host", Name: "web"}, {EnvironmentID: "env-host", Name: "secret-stack"}, {EnvironmentID: "env-host", Name: "broken"}},
		denied: map[string]bool{"secret-stack": true}, failOn: "broken",
	}
	svc.usePostBuild(PostBuild{Redeployer: fake})
	d := &storedDefinition{Definition: Definition{ID: "d1", Repository: "reg/app", CreatedBy: "alice", RedeployStacks: true}, creatorID: "u-alice"}
	run := &Run{}
	svc.redeployStacks(context.Background(), d, run, &runLog{})

	if len(fake.redeploys) != 1 || fake.redeploys[0] != "web" {
		t.Fatalf("redeployed %v, want only web: a stack the author cannot manage must be skipped", fake.redeploys)
	}
	for _, c := range fake.checked {
		if !strings.HasPrefix(c, "u-alice@") {
			t.Fatalf("the check ran for %q, not the definition's creator", c)
		}
	}
	got := map[string]RedeployOutcome{}
	for _, o := range run.Redeploys {
		got[o.Stack] = o
	}
	if o := got["secret-stack"]; o.Status != RedeploySkipped || o.Reason != ReasonNotPermitted {
		t.Fatalf("denied stack reported %+v", o)
	}
	if o := got["web"]; o.Status != RedeployDone {
		t.Fatalf("web reported %+v", o)
	}
	if o := got["broken"]; o.Status != RedeployFailed || o.Reason != "compose up failed" {
		t.Fatalf("failed stack reported %+v", o)
	}
}

func TestAfterPushNeverFailsTheBuildAndRecordsWhy(t *testing.T) {
	svc, _ := newTestService(t)
	svc.usePostBuild(PostBuild{SBOM: fakeSBOM{err: errors.New("no scanner can generate that SBOM format")}})
	d := &storedDefinition{Definition: Definition{ID: "d1", BuilderEnvironmentID: "env-builder"}}
	run := &Run{ImageRefs: []string{"reg/app:latest"}}
	svc.afterPush(context.Background(), d, run, &runLog{})
	if run.SBOMID != "" || !strings.Contains(run.SBOMError, "no scanner") {
		t.Fatalf("sbom id %q error %q", run.SBOMID, run.SBOMError)
	}
	svc.usePostBuild(PostBuild{SBOM: fakeSBOM{}})
	run = &Run{ImageRefs: []string{"reg/app:latest"}}
	svc.afterPush(context.Background(), d, run, &runLog{})
	if run.SBOMID != "sbom1" || run.SBOMError != "" {
		t.Fatalf("sbom id %q error %q", run.SBOMID, run.SBOMError)
	}
}

func TestRedeployFlagAndSBOMRoundTripThroughTheStore(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	if _, err := svc.FlagBuilder(ctx, "env-builder", "admin"); err != nil {
		t.Fatal(err)
	}
	in := validInput()
	in.RedeployStacks = true
	d, err := svc.Create(ctx, in, "u-admin", "admin")
	if err != nil || !d.RedeployStacks {
		t.Fatalf("create: %v %+v", err, d)
	}
	stored, err := svc.store.definition(ctx, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	run, err := svc.store.CreateRun(ctx, stored, TriggerManual, "admin")
	if err != nil {
		t.Fatal(err)
	}
	run.SBOMID = "sb9"
	run.Redeploys = []RedeployOutcome{{EnvironmentID: "e", Stack: "web", Status: RedeployDone}}
	if err := svc.store.finishRun(ctx, run, StatusSucceeded, "", ""); err != nil {
		t.Fatal(err)
	}
	back, err := svc.store.Run(ctx, run.ID)
	if err != nil || back.SBOMID != "sb9" || len(back.Redeploys) != 1 || back.Redeploys[0].Stack != "web" {
		t.Fatalf("run read back %+v %v", back, err)
	}
}

type fakeSPDX struct {
	err  error
	asks []string
}

func (f *fakeSPDX) GenerateSPDX(_ context.Context, envID, imageRef string) (string, error) {
	f.asks = append(f.asks, envID+"|"+imageRef)
	if f.err != nil {
		return "", f.err
	}
	return "spdx1", nil
}

// TestAfterPushStoresSPDXBesideCycloneDX guards GIT-12b: the SPDX document is generated on
// the builder for the first pushed tag, independently of the CycloneDX one, and a failure
// of either is recorded without failing the build or the other format.
func TestAfterPushStoresSPDXBesideCycloneDX(t *testing.T) {
	svc, _ := newTestService(t)
	spdx := &fakeSPDX{}
	svc.usePostBuild(PostBuild{SBOM: fakeSBOM{err: errors.New("no scanner can generate that SBOM format")}, SPDX: spdx})
	d := &storedDefinition{Definition: Definition{ID: "d1", BuilderEnvironmentID: "env-builder"}}
	run := &Run{ImageRefs: []string{"reg/app:1", "reg/app:latest"}}
	svc.afterPush(context.Background(), d, run, &runLog{})
	if run.SPDXSBOMID != "spdx1" || run.SPDXSBOMError != "" || run.SBOMError == "" {
		t.Fatalf("spdx %q/%q cyclonedx error %q", run.SPDXSBOMID, run.SPDXSBOMError, run.SBOMError)
	}
	if len(spdx.asks) != 1 || spdx.asks[0] != "env-builder|reg/app:1" {
		t.Fatalf("asked %v, want the first tag on the builder", spdx.asks)
	}

	svc.usePostBuild(PostBuild{SBOM: fakeSBOM{}, SPDX: &fakeSPDX{err: errors.New("syft exited 1: could not read image archive")}})
	run = &Run{ImageRefs: []string{"reg/app:1"}}
	svc.afterPush(context.Background(), d, run, &runLog{})
	if run.SBOMID != "sbom1" || run.SPDXSBOMID != "" || !strings.Contains(run.SPDXSBOMError, "syft exited 1") {
		t.Fatalf("cyclonedx %q spdx %q/%q", run.SBOMID, run.SPDXSBOMID, run.SPDXSBOMError)
	}
}

func TestSPDXRoundTripsThroughTheStore(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	if _, err := svc.FlagBuilder(ctx, "env-builder", "admin"); err != nil {
		t.Fatal(err)
	}
	d, err := svc.Create(ctx, validInput(), "u-admin", "admin")
	if err != nil {
		t.Fatal(err)
	}
	stored, err := svc.store.definition(ctx, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	run, err := svc.store.CreateRun(ctx, stored, TriggerManual, "admin")
	if err != nil {
		t.Fatal(err)
	}
	run.SPDXSBOMID, run.SPDXSBOMError = "spdx9", "partial"
	if err := svc.store.finishRun(ctx, run, StatusSucceeded, "", ""); err != nil {
		t.Fatal(err)
	}
	back, err := svc.store.Run(ctx, run.ID)
	if err != nil || back.SPDXSBOMID != "spdx9" || back.SPDXSBOMError != "partial" {
		t.Fatalf("run read back %+v %v", back, err)
	}
}
