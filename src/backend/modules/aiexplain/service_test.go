// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package aiexplain

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type fakeSource struct {
	bundle *Bundle
	err    error
}

func (f fakeSource) Gather(context.Context, string, string, string) (*Bundle, error) {
	return f.bundle, f.err
}

type fakeModel struct {
	available bool
	reply     string
	prompt    string
	called    bool
}

func (m *fakeModel) Available(context.Context) bool { return m.available }

func (m *fakeModel) Complete(_ context.Context, system, prompt string, _ int) (string, error) {
	m.called = true
	m.prompt = system + "\n" + prompt
	return m.reply, nil
}

func TestExplainNeverSendsSecretsOrSocketPaths(t *testing.T) {
	src := fakeSource{bundle: &Bundle{Name: "web", Items: []EvidenceItem{
		{ID: "state", Label: "state", Text: `{"env":"DB_PASSWORD=hunter2hunter2"}`},
		{ID: "logs", Label: "logs", Text: "connecting via unix:///var/run/docker.sock\nAPI_KEY=sk-live-abcdef\nboom"},
	}}}
	m := &fakeModel{available: true, reply: `{"summary":"x","cited":["logs"]}`}
	svc := &Service{Evidence: src, Model: m}
	_, err := svc.Explain(context.Background(), Request{Kind: KindContainer, ID: "web", Error: "dial tcp://10.0.0.5:2375 refused; TOKEN=abc123abc123"})
	if err != nil {
		t.Fatal(err)
	}
	for _, leak := range []string{"hunter2", "sk-live-abcdef", "docker.sock", "unix://", "tcp://10.0.0.5", "abc123abc123"} {
		if strings.Contains(m.prompt, leak) {
			t.Errorf("prompt leaked %q:\n%s", leak, m.prompt)
		}
	}
	if !strings.Contains(m.prompt, "boom") {
		t.Error("redaction removed the non-secret log content")
	}
}

func TestExplainCapsLogBytesAndKeepsTheTail(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 5000; i++ {
		b.WriteString("line of ordinary output number\n")
	}
	b.WriteString("FINAL-FAILURE-LINE\n")
	src := fakeSource{bundle: &Bundle{Name: "web", Items: []EvidenceItem{{ID: "logs", Label: "logs", Text: b.String()}}}}
	m := &fakeModel{available: true, reply: "plain text"}
	if _, err := (&Service{Evidence: src, Model: m}).Explain(context.Background(), Request{Kind: KindContainer, ID: "web"}); err != nil {
		t.Fatal(err)
	}
	if len(m.prompt) > maxPromptBytes+2048 {
		t.Errorf("prompt is %d bytes, want it bounded near %d", len(m.prompt), maxPromptBytes)
	}
	if !strings.Contains(m.prompt, "FINAL-FAILURE-LINE") {
		t.Error("the end of the log was cut")
	}
}

func TestParseAnswerKeepsOnlyListedActionsAndMarksCitations(t *testing.T) {
	items := []EvidenceItem{{ID: "state"}, {ID: "logs"}}
	raw := "```json\n" + `{"summary":"OOM killed","cited":["state"],"suggestions":[{"action":"restart"},{"action":"rm -rf /"},{"action":"restart"},{"action":"stop"}]}` + "\n```"
	res := parseAnswer(raw, items)
	if res.Summary != "OOM killed" {
		t.Fatalf("summary = %q", res.Summary)
	}
	if !res.Evidence[0].Cited || res.Evidence[1].Cited {
		t.Errorf("citations wrong: %+v", res.Evidence)
	}
	if len(res.Suggestions) != 2 || res.Suggestions[0].Action != "restart" || res.Suggestions[0].Permission != "containers.manage" {
		t.Errorf("suggestions = %+v", res.Suggestions)
	}
}

func TestExplainErrorsMapThrough(t *testing.T) {
	m := &fakeModel{available: true}
	svc := &Service{Evidence: fakeSource{err: ErrSubjectNotFound}, Model: m}
	if _, err := svc.Explain(context.Background(), Request{Kind: KindContainer, ID: "x"}); !errors.Is(err, ErrSubjectNotFound) {
		t.Errorf("err = %v", err)
	}
	if _, err := svc.Explain(context.Background(), Request{Kind: "pod", ID: "x"}); !errors.Is(err, ErrUnsupportedKind) {
		t.Errorf("err = %v", err)
	}
	if m.called {
		t.Error("model called for a failed gather")
	}
}

func TestRequireAvailableRefusesWithoutProviderAndNeverGathers(t *testing.T) {
	m := &fakeModel{available: false}
	reached := false
	h := requireAvailable(m)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true }))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/", nil))
	if rec.Code != http.StatusServiceUnavailable || reached {
		t.Fatalf("code = %d reached = %v", rec.Code, reached)
	}
	if !strings.Contains(rec.Body.String(), "err.ai.disabled") {
		t.Errorf("body = %s", rec.Body.String())
	}
	m.available = true
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/", nil))
	if !reached {
		t.Error("available provider was refused")
	}
}
