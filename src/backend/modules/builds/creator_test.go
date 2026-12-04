// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package builds

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// goneCreator answers every permission check the way the bootstrap adapter does
// for a deleted or deactivated user.
type goneCreator struct{ fakeRedeployer }

func (g *goneCreator) CanRedeploy(context.Context, string, StackRef) (bool, error) {
	return false, ErrCreatorUnavailable
}

func TestRedeployWithAGoneCreatorRecordsWhyAndRedeploysNothing(t *testing.T) {
	for name, d := range map[string]*storedDefinition{
		"creator deleted":    {Definition: Definition{ID: "d1", Repository: "reg/app", RedeployStacks: true}, creatorID: "u-gone"},
		"no creator id kept": {Definition: Definition{ID: "d2", Repository: "reg/app", CreatedBy: "alice", RedeployStacks: true}},
	} {
		svc, _ := newTestService(t)
		fake := &goneCreator{fakeRedeployer{refs: []StackRef{{EnvironmentID: "env-host", Name: "web"}}}}
		svc.usePostBuild(PostBuild{Redeployer: fake})
		run := &Run{}
		svc.redeployStacks(context.Background(), d, run, &runLog{})
		if len(fake.redeploys) != 0 {
			t.Fatalf("%s: redeployed %v with no one to act as", name, fake.redeploys)
		}
		if len(run.Redeploys) != 1 || run.Redeploys[0].Status != RedeploySkipped || run.Redeploys[0].Reason != ReasonCreatorUnavailable {
			t.Fatalf("%s: outcomes %+v, want one skipped/%s", name, run.Redeploys, ReasonCreatorUnavailable)
		}
	}
}

func TestHandleCreateStoresTheCallersUserID(t *testing.T) {
	rig := newHandlerRig(t, map[string][2]string{"builder": {"env-builder", `["builds.view","builds.manage"]`}})
	in := validInput()
	in.GitTokenRef = ""
	in.BuildArgs = map[string]string{"VERSION": "1"}
	body, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/builds", bytes.NewReader(body))
	// The display name differs from the id, so a handler that stored the name would show here.
	req = req.WithContext(context.WithValue(req.Context(), auth.UserContextKey, &auth.User{ID: "builder", Username: "Builder Name"}))
	w := httptest.NewRecorder()
	rig.h.HandleCreate(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("create answered %d %s", w.Code, w.Body)
	}
	var id string
	if err := rig.h.service.store.db.QueryRow(`SELECT id FROM build_definitions WHERE name = ?`, in.Name).Scan(&id); err != nil {
		t.Fatal(err)
	}
	d, err := rig.h.service.store.definition(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if d.creatorID != "builder" || d.CreatedBy != "Builder Name" {
		t.Fatalf("creator id %q name %q, want the caller's id kept for unattended redeploys", d.creatorID, d.CreatedBy)
	}
}

// TestMigration161BackfillsTheCreatorID runs the migration's backfill over a row
// that predates it: a known username gains its id, an unknown one stays empty.
func TestMigration161BackfillsTheCreatorID(t *testing.T) {
	svc, database := newTestService(t)
	raw, err := os.ReadFile("migrations/161_build_definition_creator_id.sql")
	if err != nil {
		t.Fatal(err)
	}
	var backfill string
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(line, "UPDATE ") {
			backfill = line
		}
	}
	if backfill == "" {
		t.Fatal("migration 161 has no backfill statement")
	}
	ctx := context.Background()
	if _, err := svc.FlagBuilder(ctx, "env-builder", "admin"); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`INSERT INTO users (id, username, password_hash) VALUES ('u-ann', 'ann', 'x')`); err != nil {
		t.Fatal(err)
	}
	for _, c := range [][2]string{{"app-ann", "ann"}, {"app-gone", "gone"}} {
		in := validInput()
		in.Name = c[0]
		if _, err := svc.Create(ctx, in, "", c[1]); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := database.Exec(backfill); err != nil {
		t.Fatalf("backfill: %v", err)
	}
	for name, want := range map[string]string{"app-ann": "u-ann", "app-gone": ""} {
		var got string
		if err := database.QueryRow(`SELECT created_by_id FROM build_definitions WHERE name = ?`, name).Scan(&got); err != nil || got != want {
			t.Fatalf("%s: created_by_id %q (%v), want %q", name, got, err, want)
		}
	}
}

// TestMountWiresPostBuildBeforeReturning: the adapters are in place by the time
// Mount hands the service back, because Mount has already started the scheduler.
func TestMountWiresPostBuildBeforeReturning(t *testing.T) {
	_, database := newTestService(t)
	app := &router.AppDeps{DB: database, Logger: slog.Default(), RBACService: rbac.NewService(database)}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	app.RegisterBackgroundContext(ctx)
	redeployer := &fakeRedeployer{}
	svc := Mount(app, nil, nil, PostBuild{SBOM: fakeSBOM{}, Redeployer: redeployer}, nil)
	if svc.sbom == nil || svc.redeployer != StackRedeployer(redeployer) {
		t.Fatalf("Mount returned without the post-build adapters: sbom %v redeployer %v", svc.sbom, svc.redeployer)
	}
}
