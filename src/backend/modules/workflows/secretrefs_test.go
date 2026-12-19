// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package workflows

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

// useByUser grants secrets.use to the listed users only, and every other key to everyone.
type useByUser map[string]bool

func (u useByUser) HasPermission(_ context.Context, userID, _ string, perm rbac.Permission) (bool, error) {
	if perm == "secrets.use" {
		return u[userID], nil
	}
	return true, nil
}

func asUser(id string) context.Context {
	return context.WithValue(context.Background(), auth.UserContextKey, &auth.User{ID: id, Username: id})
}

const refCanvas = `{"nodes":[{"id":"node-1","action":"http-request","config":{"url":"https://x.test","auth":{"token":"${secret:API_TOKEN}"}}}],"edges":[]}`

// newRefWorkflows is a workflows service over the real vault with a global API_TOKEN; "user" holds
// secrets.use, "nouse" does not. It returns the service and an existing empty workflow's id.
func newRefWorkflows(t *testing.T) (*Service, *secrets.Service, *sql.DB, string) {
	t.Helper()
	dir := t.TempDir()
	database, err := db.OpenSQLite(filepath.Join(dir, "wf.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := database.Close(); err != nil {
			t.Logf("closing: %v", err)
		}
	})
	if err := db.Migrate(database, db.DriverSQLite); err != nil {
		t.Fatal(err)
	}
	enc, err := encryption.New(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`INSERT INTO users (id, username, password_hash) VALUES ('admin', 'admin', 'x')`); err != nil {
		t.Fatal(err)
	}
	vault := secrets.NewService(database, enc, useByUser{"admin": true})
	if _, _, err := vault.Create(context.Background(), "admin", "", secrets.CreateRequest{Name: "API_TOKEN", Scope: secrets.ScopeGlobal, Value: "tok"}); err != nil {
		t.Fatal(err)
	}
	svc := NewService(database, nil, slog.New(slog.NewTextHandler(io.Discard, nil)), enc, nil, dir, nil)
	svc.SetSecretAuthorizer(useByUser{"user": true})
	wf, err := svc.Create(context.Background(), CreateInput{Name: "wf"})
	if err != nil {
		t.Fatal(err)
	}
	return svc, vault, database, wf.ID
}

func TestWorkflowSaveNeedsSecretsUse(t *testing.T) {
	svc, vault, _, id := newRefWorkflows(t)
	canvas := refCanvas
	_, err := svc.Update(asUser("nouse"), id, UpdateInput{CanvasData: &canvas})
	var denied *secrets.ReferenceDeniedError
	if !errors.As(err, &denied) || denied.Field != "auth.token" || denied.Name != "API_TOKEN" {
		t.Fatalf("nouse saved a node reference: %v", err)
	}
	if wf, err := svc.Get(context.Background(), id); err != nil || wf == nil || strings.Contains(wf.CanvasData, "API_TOKEN") {
		t.Fatalf("a refused save changed the canvas (%v)", err)
	}
	if _, err := svc.Update(asUser("user"), id, UpdateInput{CanvasData: &canvas}); err != nil {
		t.Fatalf("user: %v", err)
	}
	got, err := vault.LinkedNames(context.Background(), "workflow", id+"/node-1")
	if err != nil || len(got["auth.token"]) != 1 {
		t.Fatalf("recorded %v (%v), want auth.token under <workflow>/<node>", got, err)
	}
	// Unchanged, the node saves for anyone; the same node id in another workflow is a new link.
	if _, err := svc.Update(asUser("nouse"), id, UpdateInput{CanvasData: &canvas}); err != nil {
		t.Fatalf("an unchanged canvas was refused: %v", err)
	}
	other, err := svc.Create(context.Background(), CreateInput{Name: "other"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Update(asUser("nouse"), other.ID, UpdateInput{CanvasData: &canvas}); !errors.As(err, &denied) {
		t.Fatalf("another workflow's node-1 rode on the first one's record: %v", err)
	}
}

func TestWorkflowImportNeedsSecretsUse(t *testing.T) {
	svc, _, _, _ := newRefWorkflows(t)
	in := WorkflowExport{Kind: "mcharbor.workflow", Version: 1, Workflow: WorkflowExportRecord{Name: "imp", CanvasData: refCanvas}}
	var denied *secrets.ReferenceDeniedError
	if _, err := svc.Import(asUser("nouse"), in); !errors.As(err, &denied) {
		t.Fatalf("nouse imported a node reference: %v", err)
	}
	if _, err := svc.Import(asUser("user"), in); err != nil {
		t.Fatalf("user import: %v", err)
	}
}

func TestWorkflowUpdateRouteNamesTheRefusedReference(t *testing.T) {
	svc, _, database, id := newRefWorkflows(t)
	h := &Handler{service: svc, app: &router.AppDeps{Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), AuditLog: audit.NewLogger(database, "")}}
	r := chi.NewRouter()
	r.Put("/workflows/{id}", h.HandleUpdate)
	body, err := json.Marshal(UpdateInput{CanvasData: ptrString(refCanvas)})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPut, "/workflows/"+id, strings.NewReader(string(body))).WithContext(asUser("nouse"))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), string(ErrWorkflowSecretReferenceDenied)) ||
		!strings.Contains(rec.Body.String(), "auth.token") || !strings.Contains(rec.Body.String(), "API_TOKEN") {
		t.Fatalf("HTTP %d %s, want 403 naming auth.token and API_TOKEN", rec.Code, rec.Body.String())
	}
}

func TestWorkflowRunResolvesOnlyRecordedReferences(t *testing.T) {
	svc, _, database, id := newRefWorkflows(t)
	canvas := refCanvas
	if _, err := database.Exec(`UPDATE workflows SET canvas_data = ? WHERE id = ?`, canvas, id); err != nil {
		t.Fatal(err)
	}
	node := canvasNodes(canvas)["node-1"]
	var denied *secrets.ReferenceDeniedError

	// The upgrade seed records it under <workflow>/<node> and drops a node-id-only row.
	if _, err := database.Exec(`INSERT INTO secret_references (id, secret_id, resource_type, resource_id, field, applied_version, ref_key, created_at)
		SELECT 'old', id, 'workflow', 'node-1', 'auth.token', 1, 'old-key', '2026-01-01T00:00:00Z' FROM secrets WHERE name = 'API_TOKEN'`); err != nil {
		t.Fatal(err)
	}
	ran, err := svc.SeedSecretReferences(context.Background(), audit.NewLogger(database, ""))
	if err != nil || !ran {
		t.Fatalf("seed = %v, %v", ran, err)
	}
	resolved, err := svc.resolveNodeSecrets(context.Background(), &node, "", id)
	if err != nil {
		t.Fatalf("a seeded node reference: %v", err)
	}
	if auth, _ := resolved.Config["auth"].(map[string]interface{}); auth["token"] != "tok" {
		t.Fatalf("resolved %v", resolved.Config)
	}
	var old int
	if err := database.QueryRow(`SELECT COUNT(*) FROM secret_references WHERE resource_type = 'workflow' AND resource_id = 'node-1'`).Scan(&old); err != nil || old != 0 {
		t.Fatalf("%d node-id-only rows survive (%v)", old, err)
	}
	var audits int
	if err := database.QueryRow(`SELECT COUNT(*) FROM audit_logs WHERE action = 'workflow.secret_references_seeded'`).Scan(&audits); err != nil || audits != 1 {
		t.Fatalf("seed audit rows = %d (%v)", audits, err)
	}
	if ran, err := svc.SeedSecretReferences(context.Background(), nil); err != nil || ran {
		t.Fatalf("a second seed ran: %v, %v", ran, err)
	}
	// Once the seed is done, the same node in a workflow nobody saved is refused.
	if _, err := svc.resolveNodeSecrets(context.Background(), &node, "", "never-saved"); !errors.As(err, &denied) {
		t.Fatalf("an unrecorded node reference resolved: %v", err)
	}
}

// TestANodeCannotChangeTheWorkflowItResolvesAs: the record key comes from FlowContext.WorkflowID,
// which no node writes, and set-variable or change refuse the reserved `_` names outright.
func TestANodeCannotChangeTheWorkflowItResolvesAs(t *testing.T) {
	svc, _, _, id := newRefWorkflows(t)
	if _, err := svc.SeedSecretReferences(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	canvas := `{"nodes":[{"id":"node-1","action":"debug","config":{"token":"${secret:API_TOKEN}"}}],"edges":[]}`
	if _, err := svc.Update(asUser("user"), id, UpdateInput{CanvasData: &canvas}); err != nil {
		t.Fatal(err)
	}
	node := canvasNodes(canvas)["node-1"]
	forged := &FlowContext{FlowVars: map[string]interface{}{"_workflowId": "other"}, WorkflowID: id}
	if port, _, err := svc.ExecuteNode(context.Background(), &node, NewMsg(nil), forged, ""); err != nil || port != "output" {
		t.Fatalf("a run of the recorded workflow with a forged flow variable: %s, %v", port, err)
	}
	foreign := &FlowContext{FlowVars: map[string]interface{}{"_workflowId": id}, WorkflowID: "other"}
	var denied *secrets.ReferenceDeniedError
	if _, _, err := svc.ExecuteNode(context.Background(), &node, NewMsg(nil), foreign, ""); !errors.As(err, &denied) {
		t.Fatalf("another workflow borrowed the record through FlowVars: %v", err)
	}

	for _, n := range []CanvasNode{
		{ID: "s", Action: "set-variable", Config: map[string]interface{}{"name": "_workflowId", "value": "other"}},
		{ID: "c", Action: "change", Config: map[string]interface{}{"action_type": "set", "scope": "flow", "property": "_workflowId", "value": "other"}},
	} {
		flow := &FlowContext{FlowVars: map[string]interface{}{"_workflowId": id}, WorkflowID: id}
		if _, _, err := svc.ExecuteNode(context.Background(), &n, NewMsg(nil), flow, ""); err == nil {
			t.Fatalf("%s wrote a reserved flow variable", n.Action)
		}
		if flow.FlowVars["_workflowId"] != id || flow.WorkflowID != id {
			t.Fatalf("%s changed the workflow id: %v / %s", n.Action, flow.FlowVars["_workflowId"], flow.WorkflowID)
		}
	}
}

// TestNodeWithoutEnvironmentResolvesThroughTheRunsEnvironment: a node with no environment setting
// resolves in the run's fallback environment, so the save and the upgrade seed record the
// environment secret that run reaches, and the run then resolves it.
func TestNodeWithoutEnvironmentResolvesThroughTheRunsEnvironment(t *testing.T) {
	svc, vault, database, id := newRefWorkflows(t)
	if _, err := database.Exec(`INSERT INTO environments (id, name) VALUES ('env-a', 'a')`); err != nil {
		t.Fatal(err)
	}
	env := "env-a"
	if _, _, err := vault.Create(context.Background(), "admin", env, secrets.CreateRequest{Name: "TEAM_TOKEN", Scope: secrets.ScopeEnvironment, EnvironmentID: &env, Value: "team"}); err != nil {
		t.Fatal(err)
	}
	canvas := `{"nodes":[{"id":"node-1","action":"debug","config":{"token":"${secret:TEAM_TOKEN}"}}],"edges":[]}`
	node := canvasNodes(canvas)["node-1"]
	run := func(wf string) error {
		_, _, err := svc.ExecuteNode(context.Background(), &node, NewMsg(nil), &FlowContext{FlowVars: map[string]interface{}{}, WorkflowID: wf}, "env-a")
		return err
	}

	if _, err := svc.Update(asUser("user"), id, UpdateInput{CanvasData: &canvas}); err != nil {
		t.Fatalf("saving a node that reaches an environment secret through the run: %v", err)
	}
	if err := run(id); err != nil {
		t.Fatalf("the run in env-a: %v", err)
	}

	// Upgrade: a workflow stored before the check, seeded once, then run in env-a.
	old, err := svc.Create(context.Background(), CreateInput{Name: "old"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`UPDATE workflows SET canvas_data = ? WHERE id = ?`, canvas, old.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SeedSecretReferences(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if err := run(old.ID); err != nil {
		t.Fatalf("the seeded node in env-a: %v", err)
	}
	// With the seed done, the same node in a workflow nobody saved or seeded is refused.
	var denied *secrets.ReferenceDeniedError
	if err := run("never-saved"); !errors.As(err, &denied) {
		t.Fatalf("an unrecorded node resolved after the seed: %v", err)
	}
}

// TestWorkflowSeedSkipsAnUnreadableCanvasAndEnforces: an undecryptable canvas is skipped and
// audited, the seed completes, and a workflow created after the upgrade is enforced even while a
// seed is pending, while a pending seed never lets a run create a link.
func TestWorkflowSeedSkipsAnUnreadableCanvasAndEnforces(t *testing.T) {
	svc, _, database, id := newRefWorkflows(t)
	ctx := context.Background()
	node := canvasNodes(refCanvas)["node-1"]

	// Pending seed, workflow created before the upgrade: resolves, records nothing.
	if _, err := database.Exec(`UPDATE workflows_secret_reference_seed SET created_at = '2999-01-01 00:00:00'`); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.resolveNodeSecrets(ctx, &node, "", id); err != nil {
		t.Fatalf("a pre-upgrade node while the seed is open: %v", err)
	}
	var links int
	if err := database.QueryRow(`SELECT COUNT(*) FROM secret_references WHERE resource_type = 'workflow'`).Scan(&links); err != nil || links != 0 {
		t.Fatalf("an unchecked run created %d links (%v)", links, err)
	}

	// Pending seed, workflow created after the upgrade: enforced at once.
	if _, err := database.Exec(`UPDATE workflows_secret_reference_seed SET created_at = '2000-01-01 00:00:00'`); err != nil {
		t.Fatal(err)
	}
	svc.refSeed = secrets.NewSeedGate(database, secretRefSeedTable) // the gate reads the upgrade time once
	var denied *secrets.ReferenceDeniedError
	if _, err := svc.resolveNodeSecrets(ctx, &node, "", id); !errors.As(err, &denied) {
		t.Fatalf("a node of a post-upgrade workflow resolved unrecorded: %v", err)
	}

	broken, err := svc.Create(ctx, CreateInput{Name: "broken"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`UPDATE workflows SET canvas_data = 'enc:v1:garbage' WHERE id = ?`, broken.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`UPDATE workflows SET canvas_data = ? WHERE id = ?`, refCanvas, id); err != nil {
		t.Fatal(err)
	}
	ran, err := svc.SeedSecretReferences(ctx, audit.NewLogger(database, ""))
	if err != nil || !ran || !svc.refSeed.Complete(ctx) {
		t.Fatalf("an unreadable canvas stopped the seed: %v, %v", ran, err)
	}
	var skipped int
	if err := database.QueryRow(`SELECT COUNT(*) FROM audit_logs WHERE action = 'workflow.secret_references_seed_skipped' AND entity_id = ?`, broken.ID).Scan(&skipped); err != nil || skipped != 1 {
		t.Fatalf("skip audit rows = %d (%v)", skipped, err)
	}
	if _, err := svc.resolveNodeSecrets(ctx, &node, "", id); err != nil {
		t.Fatalf("the readable workflow was not seeded: %v", err)
	}
}

// TestWorkflowSeedSkipsANullAndAnInvalidCanvasAndFinishes: a NULL canvas_data stops no read, and a
// canvas that is not JSON is audited as skipped, so the seed finishes and the readable one is recorded.
func TestWorkflowSeedSkipsANullAndAnInvalidCanvasAndFinishes(t *testing.T) {
	svc, _, database, id := newRefWorkflows(t)
	ctx := context.Background()
	nullWf, err := svc.Create(ctx, CreateInput{Name: "null-canvas"})
	if err != nil {
		t.Fatal(err)
	}
	badWf, err := svc.Create(ctx, CreateInput{Name: "bad-json"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`UPDATE workflows SET canvas_data = NULL WHERE id = ?`, nullWf.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`UPDATE workflows SET canvas_data = ? WHERE id = ?`, `{"nodes": [`, badWf.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`UPDATE workflows SET canvas_data = ? WHERE id = ?`, refCanvas, id); err != nil {
		t.Fatal(err)
	}
	ran, err := svc.SeedSecretReferences(ctx, audit.NewLogger(database, ""))
	if err != nil || !ran || !svc.refSeed.Complete(ctx) {
		t.Fatalf("the seed did not finish: %v, %v", ran, err)
	}
	for _, wfID := range []string{nullWf.ID, badWf.ID} {
		var skipped int
		if err := database.QueryRow(`SELECT COUNT(*) FROM audit_logs WHERE action = 'workflow.secret_references_seed_skipped' AND entity_id = ?`, wfID).Scan(&skipped); err != nil || skipped != 1 {
			t.Fatalf("workflow %s: skip audit rows = %d (%v)", wfID, skipped, err)
		}
	}
	node := canvasNodes(refCanvas)["node-1"]
	if _, err := svc.resolveNodeSecrets(ctx, &node, "", id); err != nil {
		t.Fatalf("the readable workflow was not seeded: %v", err)
	}
}

func ptrString(s string) *string { return &s }
