// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/incident"
)

func fireEvent() incident.Event {
	return incident.Event{DedupKey: "a1:e1:c1", State: incident.StateFiring, Severity: incident.SeverityCritical, Title: "CPU high on web", Message: "92% for 5m"}
}

func TestOpenIsIdempotent(t *testing.T) {
	f, srv, cfg := newFakeSMAX(t)
	f.listBody = `{"entities":[{"entity_type":"Incident","properties":{"Id":"20036","Status":"Ready","PhaseId":"Log"},"ext_properties":{"ExternalId":"` + externalID("a1:e1:c1") + `"}}],"meta":{"completion_status":"OK","total_count":1}}`
	ref, err := testClient(srv).Open(context.Background(), cfg, fireEvent())
	if err != nil {
		t.Fatal(err)
	}
	if ref.ExternalID != "20036" {
		t.Fatalf("ref = %+v", ref)
	}
	if len(f.posts) != 0 {
		t.Fatalf("Open created a duplicate: %d POSTs", len(f.posts))
	}
}

func TestOpenIgnoresTerminalMatch(t *testing.T) {
	f, srv, cfg := newFakeSMAX(t)
	f.listBody = `{"entities":[{"entity_type":"Incident","properties":{"Id":"20036","Status":"Complete","PhaseId":"Close"},"ext_properties":{"ExternalId":"` + externalID("a1:e1:c1") + `"}}],"meta":{"completion_status":"OK","total_count":1}}`
	ref, err := testClient(srv).Open(context.Background(), cfg, fireEvent())
	if err != nil || ref.ExternalID != "10034" || len(f.posts) != 1 {
		t.Fatalf("flapping alert must get a fresh incident: ref=%+v err=%v posts=%d", ref, err, len(f.posts))
	}
}

func TestOpenPagesThroughLookbackAndStopsAtFivePages(t *testing.T) {
	f, srv, cfg := newFakeSMAX(t)
	f.listBody = `{"entities":[],"meta":{"completion_status":"OK","total_count":99999}}`
	if _, err := testClient(srv).Open(context.Background(), cfg, fireEvent()); err != nil {
		t.Fatal(err)
	}
	if len(f.listURLs) != 5 {
		t.Fatalf("list pages = %d, want 5", len(f.listURLs))
	}
}

func TestOpenCreatesWithMappedFields(t *testing.T) {
	f, srv, cfg := newFakeSMAX(t)
	ref, err := testClient(srv).Open(context.Background(), cfg, fireEvent())
	if err != nil || ref.ExternalID != "10034" || !strings.Contains(ref.URL, "/saw/Incident/10034/general?TENANTID=100000002") {
		t.Fatalf("ref=%+v err=%v", ref, err)
	}
	ent := f.posts[0]["entities"].([]any)[0].(map[string]any)
	props := ent["properties"].(map[string]any)
	ext := ent["ext_properties"].(map[string]any)
	if props["ImpactScope"] != "MultipleUsers" || props["Urgency"] != "TotalLossOfService" || props["RegisteredForActualService"] != "11639" {
		t.Fatalf("props = %v", props)
	}
	if ext["Operation"] != "Create" || ext["ExternalSystem"] != "McHarbor" || ext["ExternalId"] != externalID("a1:e1:c1") {
		t.Fatalf("ext = %v", ext)
	}
	if _, ok := props["Priority"]; ok {
		t.Fatal("Priority must be left to the tenant matrix")
	}
}

func TestOpenEscapesAlertTextInRichDescription(t *testing.T) {
	f, srv, cfg := newFakeSMAX(t)
	ev := fireEvent()
	ev.Message = `<script>alert(1)</script>`
	ev.Link = "javascript:alert(1)"
	if _, err := testClient(srv).Open(context.Background(), cfg, ev); err != nil {
		t.Fatal(err)
	}
	desc := f.posts[0]["entities"].([]any)[0].(map[string]any)["properties"].(map[string]any)["Description"].(string)
	if strings.Contains(desc, "<script>") || strings.Contains(desc, "javascript:") {
		t.Fatalf("description not escaped: %s", desc)
	}
}

func TestCreateFailedCompletionStatusIsPermanent(t *testing.T) {
	f, srv, cfg := newFakeSMAX(t)
	f.postBody = `{"entities":[{"entity":{"entity_type":"Incident","properties":{}},"completion_status":"FAILED","errorDetails":{"errors":[{"message":"RegisteredForActualService is mandatory","httpStatus":"400"}]}}],"meta":{"completion_status":"FAILED"}}`
	_, err := testClient(srv).Open(context.Background(), cfg, fireEvent())
	if err == nil || !errors.Is(err, incident.ErrOperatorMessage) || errors.Is(err, incident.ErrRetryable) {
		t.Fatalf("want permanent operator error, got %v", err)
	}
	if !strings.Contains(err.Error(), "RegisteredForActualService is mandatory") {
		t.Fatalf("message lost: %v", err)
	}
}

func TestResolveSendsPhaseCodeAndSolution(t *testing.T) {
	f, srv, cfg := newFakeSMAX(t)
	ev := fireEvent()
	ev.State = incident.StateResolved
	ev.Message = "CPU back to 12%"
	if err := testClient(srv).Resolve(context.Background(), cfg, incident.Ref{ExternalID: "10034"}, ev); err != nil {
		t.Fatal(err)
	}
	props := f.posts[0]["entities"].([]any)[0].(map[string]any)["properties"].(map[string]any)
	if props["Id"] != "10034" || props["PhaseId"] != "Review" || props["CompletionCode"] != "NoFaultFound" || !strings.Contains(props["Solution"].(string), "CPU back to 12%") {
		t.Fatalf("props = %v", props)
	}
}

func TestResolvePhaseCloseWhenConfigured(t *testing.T) {
	f, srv, cfg := newFakeSMAX(t)
	cfg["resolve_phase"] = "close"
	if err := testClient(srv).Resolve(context.Background(), cfg, incident.Ref{ExternalID: "1"}, fireEvent()); err != nil {
		t.Fatal(err)
	}
	props := f.posts[0]["entities"].([]any)[0].(map[string]any)["properties"].(map[string]any)
	if props["PhaseId"] != "Close" {
		t.Fatalf("props = %v", props)
	}
}

func TestUpdateAddsCommentOnly(t *testing.T) {
	f, srv, cfg := newFakeSMAX(t)
	if err := testClient(srv).Update(context.Background(), cfg, incident.Ref{ExternalID: "10034"}, fireEvent()); err != nil {
		t.Fatal(err)
	}
	ent := f.posts[0]["entities"].([]any)[0].(map[string]any)
	if len(ent["properties"].(map[string]any)) != 1 || len(ent["Comments"].([]any)) != 1 {
		t.Fatalf("update must carry only Id and one comment: %v", ent)
	}
}

func TestUpdateRejectsNonNumericRef(t *testing.T) {
	_, srv, cfg := newFakeSMAX(t)
	err := testClient(srv).Update(context.Background(), cfg, incident.Ref{ExternalID: "../x"}, fireEvent())
	if err == nil || !isOperator(err) {
		t.Fatalf("got %v", err)
	}
}

func TestTestReportsAuthorizedUserMismatch(t *testing.T) {
	_, _, cfg := newFakeSMAX(t)
	forbid := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/authenticate/") {
			write(t, w, "tok")
			return
		}
		w.WriteHeader(http.StatusForbidden)
	}))
	defer forbid.Close()
	cfg["instance_url"] = forbid.URL
	err := NewClient(forbid.Client()).Test(context.Background(), cfg)
	if err == nil || !errors.Is(err, incident.ErrOperatorMessage) || !strings.Contains(err.Error(), "Authorized User") {
		t.Fatalf("got %v", err)
	}
}

func TestTestReportsAuthorizedUserMismatchOn401(t *testing.T) {
	_, _, cfg := newFakeSMAX(t)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/authenticate/") {
			write(t, w, "tok")
			return
		}
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()
	cfg["instance_url"] = srv.URL
	err := NewClient(srv.Client()).Test(context.Background(), cfg)
	if err == nil || !errors.Is(err, incident.ErrOperatorMessage) || !strings.Contains(err.Error(), "Authorized User") {
		t.Fatalf("got %v", err)
	}
}

func TestTestRejectsPlainHTTP(t *testing.T) {
	err := NewClient(nil).Test(context.Background(), map[string]string{"instance_url": "http://smax.example", "tenant_id": "1", "username": "u", "password": "p", "external_system": "s", "service_id": "1", "completion_code": "x"})
	if err == nil || !errors.Is(err, incident.ErrOperatorMessage) {
		t.Fatalf("got %v", err)
	}
}

func TestTestAlwaysLogsInFresh(t *testing.T) {
	f, srv, cfg := newFakeSMAX(t)
	c := testClient(srv)
	for i := 0; i < 2; i++ {
		if err := c.Test(context.Background(), cfg); err != nil {
			t.Fatal(err)
		}
	}
	if f.logins != 2 {
		t.Fatalf("Test must prove the password, logins = %d", f.logins)
	}
}

func TestSendOpensOneShotIncident(t *testing.T) {
	f, srv, cfg := newFakeSMAX(t)
	if err := testClient(srv).Send(context.Background(), cfg, plugin.NotificationMessage{Title: "Backup done", Message: "ok", Level: "info"}); err != nil {
		t.Fatal(err)
	}
	if len(f.posts) != 1 {
		t.Fatalf("posts = %d", len(f.posts))
	}
}

func TestVerifyWebhookRejectsWrongSecret(t *testing.T) {
	c := NewClient(nil)
	cfg := map[string]string{"_webhook_secret": "s3cret-value"}
	for name, h := range map[string]http.Header{
		"missing": {},
		"wrong":   {"X-Mcharbor-Secret": {"s3cret-valuX"}},
		"prefix":  {"X-Mcharbor-Secret": {"s3cret"}},
	} {
		if err := c.VerifyWebhook(cfg, h, []byte(`{}`)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if err := c.VerifyWebhook(map[string]string{}, http.Header{"X-Mcharbor-Secret": {""}}, []byte(`{}`)); err == nil {
		t.Error("empty configured secret must fail closed")
	}
	if err := c.VerifyWebhook(cfg, http.Header{"X-Mcharbor-Secret": {"s3cret-value"}}, []byte(`{}`)); err != nil {
		t.Errorf("valid secret rejected: %v", err)
	}
}

func TestParseWebhookMapsPhaseAndStatus(t *testing.T) {
	got, err := NewClient(nil).ParseWebhook(context.Background(), base(), nil,
		[]byte(`{"Id":"10034","Status":"Complete","PhaseId":"Review","Assignee":"Jane Doe","Solution":"<p>fixed</p>","LastUpdateTime":"1758800000000"}`))
	if err != nil || len(got) != 1 {
		t.Fatalf("got %v %v", got, err)
	}
	if got[0].Ref.ExternalID != "10034" || got[0].State != incident.RemoteResolved || got[0].Assignee != "Jane Doe" || got[0].Note != "fixed" {
		t.Fatalf("got %+v", got[0])
	}
}

func TestParseWebhookRejectsBadBodies(t *testing.T) {
	c := NewClient(nil)
	for _, body := range []string{`nope`, `{"Status":"Ready"}`, `{"Id":"../x","Status":"Ready"}`} {
		if _, err := c.ParseWebhook(context.Background(), base(), nil, []byte(body)); err == nil {
			t.Errorf("accepted %s", body)
		}
	}
}

func TestMapRemoteBothStatusForms(t *testing.T) {
	cases := map[[2]string]incident.RemoteState{
		{"Ready", "Log"}:                           incident.RemoteOpen,
		{"InProgress", "FirstLineSupport"}:         incident.RemoteAcknowledged,
		{"RequestStatusComplete", "Close"}:         incident.RemoteClosed,
		{"Complete", "Close"}:                      incident.RemoteClosed,
		{"Complete", "Review"}:                     incident.RemoteResolved,
		{"RequestStatusRejected", "Close"}:         incident.RemoteCancelled,
		{"RequestStatusPendingVendor", "Escalate"}: incident.RemoteAcknowledged,
		{"Weird", "Unknown"}:                       incident.RemoteOpen,
	}
	for in, want := range cases {
		if got := mapRemote(in[0], in[1]); got != want {
			t.Errorf("%v = %s, want %s", in, got, want)
		}
	}
}

func TestPollReadsEachRefAndReportsNotFound(t *testing.T) {
	f, srv, cfg := newFakeSMAX(t)
	f.getBody = `{"entities":[{"entity_type":"Incident","properties":{"Id":"10034","Status":"InProgress","PhaseId":"Escalate","LastUpdateTime":1758800000000},"ext_properties":{"ExternalId":"mch-x"}}],"meta":{"completion_status":"OK","total_count":1}}`
	got, err := testClient(srv).Poll(context.Background(), cfg, []incident.Ref{{ExternalID: "10034"}})
	if err != nil || len(got) != 1 || got[0].State != incident.RemoteAcknowledged {
		t.Fatalf("got %+v err %v", got, err)
	}
	if got[0].UpdatedAt.UnixMilli() != 1758800000000 {
		t.Fatalf("numeric LastUpdateTime lost: %v", got[0].UpdatedAt)
	}
	f.getBody = `{"entities":[],"meta":{"completion_status":"OK","total_count":0}}`
	if _, err := testClient(srv).Poll(context.Background(), cfg, []incident.Ref{{ExternalID: "404"}}); !errors.Is(err, incident.ErrNotFound) {
		t.Fatalf("empty single-record result must be ErrNotFound, got %v", err)
	}
}

func TestPollBatchDropsMissingAndKeepsRest(t *testing.T) {
	f, srv, cfg := newFakeSMAX(t)
	f.getBody = `{"entities":[{"entity_type":"Incident","properties":{"Id":"1","Status":"Ready","PhaseId":"Log"}}],"meta":{"completion_status":"OK","total_count":1}}`
	refs := []incident.Ref{{ExternalID: "1"}, {ExternalID: "bad id"}, {ExternalID: "2"}}
	got, err := testClient(srv).Poll(context.Background(), cfg, refs)
	if err != nil || len(got) != 2 {
		t.Fatalf("got %+v err %v", got, err)
	}
}

func TestMillisAcceptsScientificNotation(t *testing.T) {
	if got := millis("1.7588e+12", zeroTime()); got.UnixMilli() != 1758800000000 {
		t.Fatalf("got %v", got)
	}
}

func TestSecretsNeverReachOperatorText(t *testing.T) {
	f, srv, cfg := newFakeSMAX(t)
	f.postBody = `{"entities":[{"completion_status":"FAILED","errorDetails":{"errors":[{"message":"bad login pw for mch"}]}}]}`
	_, err := testClient(srv).Open(context.Background(), cfg, fireEvent())
	if err == nil || strings.Contains(err.Error(), "pw") && !strings.Contains(err.Error(), "[redacted]") {
		t.Fatalf("password leaked: %v", err)
	}
	_ = io.Discard
}
