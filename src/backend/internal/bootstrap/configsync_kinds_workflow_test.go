// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package bootstrap

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/modules/configsync"
	"github.com/therealmcsparrow/mcharbor/modules/workflows"
)

// fakeWorkflows is an in-memory workflowStore.
type fakeWorkflows struct{ items []workflows.Workflow }

func (f *fakeWorkflows) List(context.Context, string, int, int) ([]workflows.Workflow, int64, error) {
	return append([]workflows.Workflow(nil), f.items...), int64(len(f.items)), nil
}

func (f *fakeWorkflows) Import(_ context.Context, in workflows.WorkflowExport) (*workflows.Workflow, error) {
	wf := workflows.Workflow{ID: "wf-new", Name: in.Workflow.Name, Description: in.Workflow.Description, Status: "draft",
		CanvasData: in.Workflow.CanvasData, Variables: in.Workflow.Variables}
	f.items = append(f.items, wf)
	return &wf, nil
}

func (f *fakeWorkflows) Update(_ context.Context, id string, in workflows.UpdateInput) (*workflows.Workflow, error) {
	for i := range f.items {
		if f.items[i].ID != id {
			continue
		}
		wf := &f.items[i]
		if in.Description != nil {
			wf.Description = *in.Description
		}
		if in.Status != nil {
			wf.Status = *in.Status
		}
		if in.CanvasData != nil {
			wf.CanvasData = *in.CanvasData
		}
		if in.Variables != nil {
			wf.Variables = *in.Variables
		}
		return wf, nil
	}
	return nil, nil
}

func (f *fakeWorkflows) Delete(_ context.Context, id string) (bool, error) {
	for i := range f.items {
		if f.items[i].ID == id {
			f.items = append(f.items[:i], f.items[i+1:]...)
			return true, nil
		}
	}
	return false, nil
}

type fakeVault map[string]bool

func (v fakeVault) SecretExists(_ context.Context, name string) (bool, error) { return v[name], nil }

const sshCanvas = `{"nodes":[{"id":"n1","type":"action","action":"ssh-exec","label":"Run","config":{
	"host":"db.internal","username":"ops","password":"hunter2-plain","command":"uptime",
	"headers":{"Authorization":"Bearer abc"},"url":"https://bob:s3cret@git.example/x.git",
	"token":"${secret:DEPLOY_TOKEN}"}}],"edges":[]}`

func workflowFixture() (*fakeWorkflows, workflowKind, *configsync.Service) {
	store := &fakeWorkflows{items: []workflows.Workflow{{ID: "wf1", Name: "nightly", Description: "d", Status: "active",
		CanvasData: sshCanvas, Variables: `{"region":"eu","apiKey":"k-123"}`}}}
	k := workflowKind{svc: store, secrets: fakeVault{"DEPLOY_TOKEN": true}}
	return store, k, configsync.NewService(k)
}

func TestWorkflowExportNeverCarriesASecretInClear(t *testing.T) {
	_, _, svc := workflowFixture()
	docs, err := svc.Export(context.Background(), []string{"Workflow"}, allowEverything)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := configsync.EncodeStream(docs)
	if err != nil {
		t.Fatal(err)
	}
	out := string(raw)
	for _, secret := range []string{"hunter2-plain", "Bearer abc", "s3cret", "k-123"} {
		if strings.Contains(out, secret) {
			t.Errorf("export leaked %q:\n%s", secret, out)
		}
	}
	for _, kept := range []string{"db.internal", "uptime", "${secret:DEPLOY_TOKEN}", "eu"} {
		if !strings.Contains(out, kept) {
			t.Errorf("export dropped the safe value %q:\n%s", kept, out)
		}
	}
}

func TestWorkflowRoundTripKeepsStoredSecretsOnChange(t *testing.T) {
	store, _, svc := workflowFixture()
	ctx := context.Background()
	docs, err := svc.Export(ctx, []string{"Workflow"}, allowEverything)
	if err != nil {
		t.Fatal(err)
	}
	docs = encodeDecode(t, docs)
	plan, err := svc.Plan(ctx, docs, false, allowEverything)
	if err != nil {
		t.Fatal(err)
	}
	if s := plan.Summary; s.Change+s.Create+s.Invalid != 0 {
		t.Fatalf("re-importing the export is not a no-op: %+v %+v", s, plan.Steps)
	}
	docs[0].Spec["description"] = "edited"
	plan, err = svc.Plan(ctx, docs, false, allowEverything)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Summary.Change != 1 {
		t.Fatalf("description edit not planned: %+v", plan.Steps)
	}
	if _, err := svc.Apply(ctx, docs, false, plan.Fingerprint, allowEverything, nil); err != nil {
		t.Fatal(err)
	}
	wf := store.items[0]
	if wf.Description != "edited" || !strings.Contains(wf.CanvasData, "hunter2-plain") || !strings.Contains(wf.Variables, "k-123") {
		t.Fatalf("the stored credentials were not kept: %+v", wf)
	}
	var canvas map[string]any
	if err := json.Unmarshal([]byte(wf.CanvasData), &canvas); err != nil {
		t.Fatalf("the stored canvas is no longer JSON: %v", err)
	}
}

func TestWorkflowImportRefusesUnresolvableReferencesAndLiterals(t *testing.T) {
	_, _, svc := workflowFixture()
	ctx := context.Background()
	newDoc := func(config map[string]any) configsync.Doc {
		return configsync.Doc{APIVersion: configsync.APIVersion, Kind: "Workflow", Metadata: configsync.Metadata{Name: "fresh"},
			Spec: map[string]any{"status": "draft", "canvas": map[string]any{"nodes": []any{
				map[string]any{"id": "n1", "action": "ssh-exec", "config": config}}}}}
	}
	cases := []struct {
		name   string
		config map[string]any
		reason string
	}{
		{"placeholder copied from another instance", map[string]any{"password": "${secret:WF_ABCD_PASSWORD}"}, configsync.ReasonUnresolvedSecret},
		{"literal password", map[string]any{"password": "plain"}, configsync.ReasonSecretLiteral},
		{"credentials in a URL", map[string]any{"url": "https://u:p@host/x"}, configsync.ReasonSecretLiteral},
	}
	for _, c := range cases {
		plan, err := svc.Plan(ctx, []configsync.Doc{newDoc(c.config)}, false, allowEverything)
		if err != nil {
			t.Fatal(err)
		}
		st := plan.Steps[0]
		if st.Name != "fresh" {
			st = plan.Steps[1]
		}
		if st.Action != configsync.ActionInvalid || st.Reason != c.reason {
			t.Errorf("%s: step = %+v, want invalid %s", c.name, st, c.reason)
		}
	}
	plan, err := svc.Plan(ctx, []configsync.Doc{newDoc(map[string]any{"password": "${secret:DEPLOY_TOKEN}"})}, false, allowEverything)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Summary.Invalid != 0 || plan.Summary.Create != 1 {
		t.Fatalf("a reference the vault answers was refused: %+v", plan.Steps)
	}
}
