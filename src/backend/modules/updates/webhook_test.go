// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package updates

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/encryption"
)

func sign(secret, body string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(body))
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

type webhookFixture struct {
	runner  *ContainerRunner
	targets *fakeTargets
	policy  Policy
	h       *Handler
	hook    *WebhookSecret
	router  http.Handler
	base    int64
}

func newWebhookFixture(t *testing.T, kind string, runnerOn bool) *webhookFixture {
	t.Helper()
	runner, targets, p, h := newRunnerFixture(t, PolicyGates{}, nil)
	enc, err := encryption.New(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	h.webhooks = NewWebhookService(runner.db, enc)
	runner.trigger = NewEventTrigger(runner, context.Background)
	if err := setRunnerEnabled(context.Background(), runner.db, runnerOn); err != nil {
		t.Fatal(err)
	}
	hook, err := h.webhooks.Create(context.Background(), CreateWebhookInput{Name: "registry", Kind: kind})
	if err != nil {
		t.Fatal(err)
	}
	r := chi.NewRouter()
	r.Post("/api/webhooks/updates/{id}", h.HandleWebhookDelivery)
	return &webhookFixture{runner: runner, targets: targets, policy: p, h: h, hook: hook, router: r, base: time.Now().Unix()}
}

func (f *webhookFixture) post(body string, header map[string]string, query string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/webhooks/updates/"+f.hook.ID+query, strings.NewReader(body))
	for k, v := range header {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	f.router.ServeHTTP(w, req)
	return w
}

// signed sends a generic delivery signed over "<timestamp>.<body>". The delivery
// label "d-N" sets the timestamp to N seconds before the fixture's base, so two
// labels are two distinct deliveries and one label is one delivery.
func (f *webhookFixture) signed(body, delivery string) *httptest.ResponseRecorder {
	n, err := strconv.Atoi(strings.TrimPrefix(delivery, "d-"))
	if err != nil {
		n = 0
	}
	return f.signedAt(body, f.base-int64(n))
}

func (f *webhookFixture) signedAt(body string, ts int64) *httptest.ResponseRecorder {
	stamp := strconv.FormatInt(ts, 10)
	return f.post(body, map[string]string{"X-Hub-Signature-256": sign(f.hook.Secret, stamp+"."+body), "X-Mcharbor-Timestamp": stamp}, "")
}

const nginxPush = `{"repository":"nginx","tag":"1.27"}`

func TestWebhookSecretIsEncryptedAtRestAndShownOnce(t *testing.T) {
	f := newWebhookFixture(t, WebhookGeneric, true)
	if !strings.HasPrefix(f.hook.Secret, "uwh_") {
		t.Fatalf("secret = %q", f.hook.Secret)
	}
	var stored string
	if err := f.runner.db.QueryRow(`SELECT secret FROM update_webhooks WHERE id = ?`, f.hook.ID).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if stored == "" || strings.Contains(stored, f.hook.Secret) || !encryption.IsEncrypted(stored) {
		t.Fatalf("secret must be encrypted at rest, stored %q", stored)
	}
	list, err := f.h.webhooks.List(context.Background())
	if err != nil || len(list) != 1 || list[0].Path != "/api/webhooks/updates/"+f.hook.ID {
		t.Fatalf("list = %+v %v", list, err)
	}
}

func TestWebhookBadSignatureIsRefusedAndQueuesNothing(t *testing.T) {
	f := newWebhookFixture(t, WebhookGeneric, true)
	for name, header := range map[string]map[string]string{
		"wrong hmac":                             {"X-Hub-Signature-256": sign("other", nginxPush)},
		"no headers":                             {},
		"wrong token":                            {"X-Mcharbor-Token": "nope"},
		"timestamp not covered by the signature": {"X-Hub-Signature-256": sign(f.hook.Secret, nginxPush), "X-Mcharbor-Timestamp": strconv.FormatInt(f.base, 10)},
	} {
		if w := f.post(nginxPush, header, ""); w.Code != http.StatusUnauthorized {
			t.Fatalf("%s: status %d, want 401", name, w.Code)
		}
	}
	f.runner.Wait()
	if got := f.targets.appliedIDs(); len(got) != 0 {
		t.Fatalf("a refused delivery applied %v", got)
	}
}

func TestWebhookReplayIsRefused(t *testing.T) {
	f := newWebhookFixture(t, WebhookGeneric, true)
	if w := f.signed(nginxPush, "d-1"); w.Code != http.StatusOK {
		t.Fatalf("first delivery: %d %s", w.Code, w.Body.String())
	}
	if w := f.signed(nginxPush, "d-1"); w.Code != http.StatusConflict {
		t.Fatalf("replayed delivery: %d, want 409", w.Code)
	}
	f.runner.Wait()
}

func TestWebhookReplayWindowPrunesOldDeliveries(t *testing.T) {
	f := newWebhookFixture(t, WebhookGeneric, true)
	svc := f.h.webhooks
	base := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	svc.now = func() time.Time { return base }
	if err := svc.Remember(context.Background(), f.hook.ID, "old"); err != nil {
		t.Fatal(err)
	}
	svc.now = func() time.Time { return base.Add(25 * time.Hour) }
	if err := svc.Remember(context.Background(), f.hook.ID, "old"); err != nil {
		t.Fatalf("an id older than 24h must be accepted again: %v", err)
	}
	var n int
	if err := f.runner.db.QueryRow(`SELECT COUNT(*) FROM update_webhook_deliveries`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("rows after prune = %d %v", n, err)
	}
}

func TestWebhookMatchingPolicyIsEnqueued(t *testing.T) {
	f := newWebhookFixture(t, WebhookGeneric, true)
	if w := f.signed(nginxPush, "d-1"); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"started":1`) {
		t.Fatalf("delivery: %d %s", w.Code, w.Body.String())
	}
	f.runner.Wait()
	if got := f.targets.appliedIDs(); len(got) != 1 {
		t.Fatalf("want the nginx container updated once, got %v", got)
	}
	rows := historyOf(t, f.runner, f.policy.ID)
	if len(rows) != 1 || rows[0].Detail == nil || rows[0].Detail.Trigger != "webhook" {
		t.Fatalf("history = %+v", rows)
	}
}

func TestWebhookUnrelatedImageStartsNothingAndLeavesPolicyAlone(t *testing.T) {
	f := newWebhookFixture(t, WebhookGeneric, true)
	w := f.signed(`{"repository":"redis","tag":"7"}`, "d-1")
	f.runner.Wait()
	if w.Code != http.StatusOK || len(f.targets.appliedIDs()) != 0 {
		t.Fatalf("unrelated push: %d applied=%v", w.Code, f.targets.appliedIDs())
	}
	got, err := f.runner.svc.ByID(context.Background(), f.policy.ID)
	if err != nil || got.LastRunAt != "" {
		t.Fatalf("an unrelated event must not touch last-run: %+v %v", got, err)
	}
}

func TestWebhookDoesNothingWhileTheRunnerIsOff(t *testing.T) {
	f := newWebhookFixture(t, WebhookGeneric, false)
	w := f.signed(nginxPush, "d-1")
	f.runner.Wait()
	if w.Code != http.StatusOK || len(f.targets.appliedIDs()) != 0 || !strings.Contains(w.Body.String(), "runner off") {
		t.Fatalf("runner off: %d %s applied=%v", w.Code, w.Body.String(), f.targets.appliedIDs())
	}
}

func TestWebhookRepeatedPushIsDebounced(t *testing.T) {
	f := newWebhookFixture(t, WebhookGeneric, true)
	f.signed(nginxPush, "d-1")
	f.runner.Wait()
	w := f.signed(nginxPush, "d-2")
	f.runner.Wait()
	if !strings.Contains(w.Body.String(), "debounced") || len(f.targets.appliedIDs()) != 1 {
		t.Fatalf("second push inside the window must be debounced: %s applied=%v", w.Body.String(), f.targets.appliedIDs())
	}
	f.runner.trigger.window = 0
	f.signed(nginxPush, "d-3")
	f.runner.Wait()
	if len(f.targets.appliedIDs()) != 2 {
		t.Fatalf("after the window a push checks again, applied=%v", f.targets.appliedIDs())
	}
}

func TestWebhookDockerHubTokenInQuery(t *testing.T) {
	f := newWebhookFixture(t, WebhookDockerHub, true)
	body := `{"push_data":{"tag":"1.27"},"repository":{"repo_name":"library/nginx"}}`
	if w := f.post(body, nil, "?token=wrong"); w.Code != http.StatusUnauthorized {
		t.Fatalf("wrong token: %d", w.Code)
	}
	if w := f.post(body, nil, "?token="+url.QueryEscape(f.hook.Secret)); w.Code != http.StatusOK {
		t.Fatalf("right token: %d %s", w.Code, w.Body.String())
	}
	f.runner.Wait()
	if len(f.targets.appliedIDs()) != 1 {
		t.Fatalf("library/nginx must match nginx:1.27, applied=%v", f.targets.appliedIDs())
	}
}

func TestPullEventIsScopedToItsEnvironmentAndDebounced(t *testing.T) {
	f := newWebhookFixture(t, WebhookGeneric, true)
	ctx := context.Background()
	f.runner.ImagePulled(ctx, "env2", "nginx:1.27", "pull")
	f.runner.ImagePulled(ctx, "env1", "redis:7", "pull")
	f.runner.ImagePulled(ctx, "env1", "nginx:1.27", "push")
	f.runner.Wait()
	if got := f.targets.appliedIDs(); len(got) != 0 {
		t.Fatalf("wrong env, wrong image and wrong action must not run: %v", got)
	}
	f.runner.ImagePulled(ctx, "env1", "nginx:1.27", "pull")
	f.runner.ImagePulled(ctx, "env1", "nginx:1.27", "pull")
	f.runner.Wait()
	if got := f.targets.appliedIDs(); len(got) != 1 {
		t.Fatalf("a burst of pulls checks once, got %v", got)
	}
	if rows := historyOf(t, f.runner, f.policy.ID); len(rows) != 1 || rows[0].Detail.Trigger != "pull" {
		t.Fatalf("history = %+v", rows)
	}
}

func TestParseImagePushPerKind(t *testing.T) {
	gh := http.Header{"X-Github-Event": {"package"}}
	cases := []struct {
		kind, body string
		h          http.Header
		repo, tag  string
		ignored    bool
	}{
		{WebhookGitHub, `{"action":"published","package":{"name":"App","namespace":"Acme","package_type":"CONTAINER","package_version":{"container_metadata":{"tag":{"name":"v2"}}}}}`, gh, "ghcr.io/acme/app", "v2", false},
		{WebhookGitHub, `{"action":"published","package":{"name":"lib","namespace":"acme","package_type":"npm"}}`, gh, "", "", true},
		{WebhookHarbor, `{"type":"PUSH_ARTIFACT","event_data":{"resources":[{"tag":"3","resource_url":"harbor.lan/proj/web:3"}],"repository":{"repo_full_name":"proj/web"}}}`, nil, "harbor.lan/proj/web", "3", false},
		{WebhookHarbor, `{"type":"DELETE_ARTIFACT"}`, nil, "", "", true},
		{WebhookGeneric, `{"image":"ghcr.io/acme/app:v9"}`, nil, "ghcr.io/acme/app", "v9", false},
		{WebhookGeneric, `not json`, nil, "", "", true},
	}
	for _, c := range cases {
		got, err := parseImagePush(c.kind, c.h, []byte(c.body))
		if c.ignored {
			if err == nil {
				t.Fatalf("%s %s: want ignored, got %+v", c.kind, c.body, got)
			}
			continue
		}
		if err != nil || len(got) != 1 || got[0].Repo != c.repo || got[0].Tag != c.tag {
			t.Fatalf("%s: got %+v %v, want %s:%s", c.kind, got, err, c.repo, c.tag)
		}
	}
}

func TestImageScopeNormalizesHubNames(t *testing.T) {
	s := ImageScope{Repo: "docker.io/library/nginx", Tag: "1.27"}
	for image, want := range map[string]bool{
		"nginx:1.27": true, "library/nginx:1.27": true, "nginx:1.26": false, "nginx": false, "redis:1.27": false,
		"ghcr.io/acme/nginx:1.27": false, "nginx@sha256:abc": false,
	} {
		if got := s.matches(image, "latest"); got != want {
			t.Fatalf("%s: matches = %v, want %v", image, got, want)
		}
	}
	if !s.matches("nginx:1.20", "semver") {
		t.Fatal("a semver policy follows any tag of the repository")
	}
}

func TestWebhookGenericWithoutATimestampIsRefused(t *testing.T) {
	f := newWebhookFixture(t, WebhookGeneric, true)
	w := f.post(nginxPush, map[string]string{"X-Hub-Signature-256": sign(f.hook.Secret, nginxPush)}, "")
	if w.Code != http.StatusBadRequest {
		t.Fatalf("an untimestamped generic delivery can be replayed after its ledger entry is pruned: %d", w.Code)
	}
	f.runner.Wait()
	if len(f.targets.appliedIDs()) != 0 {
		t.Fatal("a refused delivery applied something")
	}
}

// The hole this closes: once the 24 h ledger entry is pruned, a captured delivery
// verified again. Its signed timestamp is what now refuses it.
func TestWebhookOldDeliveryIsRefusedOnceItsLedgerEntryIsPruned(t *testing.T) {
	f := newWebhookFixture(t, WebhookGeneric, true)
	old := time.Now().Add(-25 * time.Hour).Unix()
	if w := f.signedAt(nginxPush, old); w.Code != http.StatusBadRequest {
		t.Fatalf("a 25 h old delivery: %d, want 400", w.Code)
	}
	future := time.Now().Add(3 * time.Hour).Unix()
	if w := f.signedAt(nginxPush, future); w.Code != http.StatusBadRequest {
		t.Fatalf("a delivery from the future: %d, want 400", w.Code)
	}
	if w := f.signedAt(nginxPush, time.Now().Unix()); w.Code != http.StatusOK {
		t.Fatalf("a fresh delivery: %d", w.Code)
	}
	f.runner.Wait()
}

// A sender's own id header is not signed, so changing it must not buy a second delivery.
func TestWebhookChangingAnUnsignedIDHeaderDoesNotDodgeTheLedger(t *testing.T) {
	f := newWebhookFixture(t, WebhookGitHub, true)
	body := `{"action":"published","package":{"name":"app","namespace":"acme","package_type":"container","package_version":{"container_metadata":{"tag":{"name":"v1"}}}}}`
	send := func(id string) int {
		return f.post(body, map[string]string{"X-Hub-Signature-256": sign(f.hook.Secret, body), "X-GitHub-Event": "package", "X-GitHub-Delivery": id}, "").Code
	}
	if c := send("a"); c != http.StatusOK {
		t.Fatalf("first: %d", c)
	}
	if c := send("b"); c != http.StatusConflict {
		t.Fatalf("same signed body under another id header: %d, want 409", c)
	}
	f.runner.Wait()
}

func TestWebhookPayloadPushTimeIsHeldToTheWindow(t *testing.T) {
	f := newWebhookFixture(t, WebhookDockerHub, true)
	stale := `{"push_data":{"tag":"1.27","pushed_at":` + strconv.FormatInt(time.Now().Add(-30*time.Hour).Unix(), 10) + `},"repository":{"repo_name":"library/nginx"}}`
	if w := f.post(stale, nil, "?token="+url.QueryEscape(f.hook.Secret)); w.Code != http.StatusBadRequest {
		t.Fatalf("a push stamped 30 h ago: %d, want 400", w.Code)
	}
}

func addEnvironment(t *testing.T, f *webhookFixture, id string) {
	t.Helper()
	if _, err := f.runner.db.Exec(`INSERT INTO environments (id, name) VALUES (?, ?)`, id, id); err != nil {
		t.Fatal(err)
	}
}

func TestWebhookScopedToAnotherPolicyStartsNothing(t *testing.T) {
	f := newWebhookFixture(t, WebhookGeneric, true)
	other, err := f.h.service.Create(context.Background(), CreatePolicyInput{Name: "other", AutoRestart: true, ContainerMatch: "no-such-container"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.h.webhooks.SetScope(context.Background(), f.hook.ID, WebhookScopeInput{PolicyIDs: []string{other.ID}}); err != nil {
		t.Fatal(err)
	}
	w := f.signed(nginxPush, "d-1")
	f.runner.Wait()
	if w.Code != http.StatusOK || len(f.targets.appliedIDs()) != 0 || len(historyOf(t, f.runner, f.policy.ID)) != 0 {
		t.Fatalf("the unscoped policy must stay out of a webhook scoped to another: %d %s applied=%v", w.Code, w.Body.String(), f.targets.appliedIDs())
	}
	if _, err := f.h.webhooks.SetScope(context.Background(), f.hook.ID, WebhookScopeInput{PolicyIDs: []string{f.policy.ID}}); err != nil {
		t.Fatal(err)
	}
	w = f.signed(nginxPush, "d-2")
	f.runner.Wait()
	if !strings.Contains(w.Body.String(), `"started":1`) {
		t.Fatalf("scoped to the matching policy: %s", w.Body.String())
	}
}

func TestWebhookScopedToAnotherEnvironmentTouchesNoContainer(t *testing.T) {
	f := newWebhookFixture(t, WebhookGeneric, true)
	addEnvironment(t, f, "envB")
	if _, err := f.h.webhooks.SetScope(context.Background(), f.hook.ID, WebhookScopeInput{EnvironmentIDs: []string{"envB"}}); err != nil {
		t.Fatal(err)
	}
	f.signed(nginxPush, "d-1")
	f.runner.Wait()
	if got := f.targets.appliedIDs(); len(got) != 0 {
		t.Fatalf("the only container is in env1, outside the scope, yet %v was applied", got)
	}
	addEnvironment(t, f, "env1")
	if _, err := f.h.webhooks.SetScope(context.Background(), f.hook.ID, WebhookScopeInput{EnvironmentIDs: []string{"env1"}}); err != nil {
		t.Fatal(err)
	}
	f.signed(nginxPush, "d-2")
	f.runner.Wait()
	if got := f.targets.appliedIDs(); len(got) != 1 {
		t.Fatalf("scoped to env1, got %v", got)
	}
}

func TestWebhookScopeRefusesUnknownIDsAndEmptyLiftsTheLimit(t *testing.T) {
	f := newWebhookFixture(t, WebhookGeneric, true)
	ctx := context.Background()
	if _, err := f.h.webhooks.SetScope(ctx, f.hook.ID, WebhookScopeInput{PolicyIDs: []string{"nope"}}); !errors.Is(err, ErrWebhookScopeInvalid) {
		t.Fatalf("unknown policy: %v", err)
	}
	if _, err := f.h.webhooks.SetScope(ctx, f.hook.ID, WebhookScopeInput{EnvironmentIDs: []string{"nope"}}); !errors.Is(err, ErrWebhookScopeInvalid) {
		t.Fatalf("unknown environment: %v", err)
	}
	if _, err := f.h.webhooks.Create(ctx, CreateWebhookInput{Name: "x", Kind: WebhookGeneric, PolicyIDs: []string{"nope"}}); !errors.Is(err, ErrWebhookScopeInvalid) {
		t.Fatalf("create with unknown policy: %v", err)
	}
	if _, err := f.h.webhooks.SetScope(ctx, "missing", WebhookScopeInput{}); !errors.Is(err, ErrWebhookNotFound) {
		t.Fatalf("unknown webhook: %v", err)
	}
	got, err := f.h.webhooks.SetScope(ctx, f.hook.ID, WebhookScopeInput{PolicyIDs: []string{f.policy.ID}})
	if err != nil || len(got.PolicyIDs) != 1 {
		t.Fatalf("scope not stored: %+v %v", got, err)
	}
	got, err = f.h.webhooks.SetScope(ctx, f.hook.ID, WebhookScopeInput{})
	if err != nil || len(got.PolicyIDs) != 0 || len(got.EnvironmentIDs) != 0 {
		t.Fatalf("an empty scope must lift the limit: %+v %v", got, err)
	}
}

func TestWebhookScopesDoNotDebounceEachOther(t *testing.T) {
	f := newWebhookFixture(t, WebhookGeneric, true)
	other, err := f.h.service.Create(context.Background(), CreatePolicyInput{Name: "other", AutoRestart: true})
	if err != nil {
		t.Fatal(err)
	}
	trig := f.runner.trigger
	a := trig.Enqueue(context.Background(), "webhook", ImageScope{Repo: "redis", Tag: "7", PolicyIDs: []string{other.ID}})
	b := trig.Enqueue(context.Background(), "webhook", ImageScope{Repo: "redis", Tag: "7", PolicyIDs: []string{f.policy.ID}})
	f.runner.Wait()
	if a.Debounce || b.Debounce {
		t.Fatalf("differently scoped events for one image must both run: %+v %+v", a, b)
	}
}
