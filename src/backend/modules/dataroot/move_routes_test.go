// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package dataroot

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// newMoveRoutes serves the real route table over an engine fixture; sudo says whether the caller
// holds a live step-up window.
func newMoveRoutes(t *testing.T, ef *engineFixture, sudo *bool) {
	t.Helper()
	app := &router.AppDeps{DB: ef.svc.db, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), RBACService: rbac.NewService(ef.svc.db)}
	h := NewHandler(app, ef.svc)
	h.sudo = func(*http.Request) bool { return *sudo }
	Mount(app, h)
	root := chi.NewRouter()
	root.Route("/api", func(r chi.Router) { app.MountProtectedRoutes(r) })
	ef.router = root
}

func startBody() MoveStartInput {
	return MoveStartInput{ToRoot: newRoot, Items: []Selection{{Kind: "container", Ref: "a"}}}
}

func TestStartMoveNeedsTheKeyTheGlobalManageGrantAndAStepUp(t *testing.T) {
	ef := newEngineFixture(t, "a")
	sudo := false
	newMoveRoutes(t, ef, &sudo)
	wantStatus(t, ef.call(t, userGlob, http.MethodPost, envAgent+"/moves", startBody()), http.StatusForbidden, "manage without data_root.move")
	rec := ef.call(t, userMover, http.MethodPost, envAgent+"/moves", startBody())
	wantStatus(t, rec, http.StatusForbidden, "no step-up window")
	if got := codeOf(t, rec); got != string(i18n.ErrSudoRequired) {
		t.Fatalf("code = %s, want %s", got, i18n.ErrSudoRequired)
	}
	if got := storedRoot(t, ef.routeFixture, envAgent); got != oldRoot {
		t.Fatalf("a refused start moved the root to %s", got)
	}
	sudo = true
	rec = ef.call(t, userMover, http.MethodPost, envAgent+"/moves", startBody())
	wantStatus(t, rec, http.StatusAccepted, "start")
	var started struct {
		Success bool        `json:"success"`
		Data    MoveStarted `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &started); err != nil || !started.Success || started.Data.ID == "" {
		t.Fatalf("202 body = %s", rec.Body.String())
	}
	wantStatus(t, ef.call(t, userMover, http.MethodPost, envAgent+"/moves", startBody()), http.StatusConflict, "second move while one is open")

	wantStatus(t, ef.call(t, userView, http.MethodGet, envAgent+"/moves", nil), http.StatusForbidden, "list with environments.view only")
	rec = ef.call(t, userGlob, http.MethodGet, envAgent+"/moves", nil)
	wantStatus(t, rec, http.StatusOK, "list")
	var list struct {
		Data []MoveView `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || len(list.Data) != 1 || list.Data[0].ID != started.Data.ID || len(list.Data[0].Items) != 1 {
		t.Fatalf("list = %s", rec.Body.String())
	}
	if rec.Header().Get("X-Total-Count") != "1" {
		t.Fatalf("X-Total-Count = %q", rec.Header().Get("X-Total-Count"))
	}
	it := list.Data[0].Items[0]
	if it.Kind != "container" || it.Ref != "a" || it.OldPath != oldRoot+"/a" || it.NewPath != newRoot+"/a" || it.Phase != ItemPending {
		t.Fatalf("item = %+v", it)
	}
	wantStatus(t, ef.call(t, userView, http.MethodGet, envAgent+"/moves/"+started.Data.ID, nil), http.StatusForbidden, "detail with environments.view only")
	wantStatus(t, ef.call(t, userGlob, http.MethodGet, envAgent+"/moves/"+started.Data.ID, nil), http.StatusOK, "detail")
	wantStatus(t, ef.call(t, userGlob, http.MethodGet, envTCP+"/moves/"+started.Data.ID, nil), http.StatusNotFound, "another environment's move")
}

func TestKeepAndDeleteNowRoutes(t *testing.T) {
	ef := newEngineFixture(t, "a")
	sudo := true
	newMoveRoutes(t, ef, &sudo)
	m, it := inGrace(t, ef, 24)
	path := envAgent + "/moves/" + m.ID + "/items/" + it.ID
	wantStatus(t, ef.call(t, userGlob, http.MethodPost, path+"/keep", nil), http.StatusForbidden, "keep without data_root.move")
	wantStatus(t, ef.call(t, userMover, http.MethodPost, envAgent+"/moves/"+m.ID+"/items/nope/keep", nil), http.StatusNotFound, "unknown item")
	wantStatus(t, ef.call(t, userMover, http.MethodPost, path+"/keep", nil), http.StatusOK, "keep")

	sudo = false
	rec := ef.call(t, userMover, http.MethodPost, path+"/delete-now", nil)
	wantStatus(t, rec, http.StatusForbidden, "delete-now without step-up")
	if codeOf(t, rec) != string(i18n.ErrSudoRequired) || ef.oldCopyGone(it) {
		t.Fatal("delete-now ran without a step-up window")
	}
	sudo = true
	ef.part.path["intruder"] = oldRoot + "/a"
	wantStatus(t, ef.call(t, userMover, http.MethodPost, path+"/delete-now", nil), http.StatusAccepted, "delete-now with the copy in use")
	ef.svc.engine.wg.Wait()
	if kept := ef.items(t, m)["a"]; kept.Phase != ItemKept || kept.ErrorCode != ItemReasonInUse || ef.oldCopyGone(it) {
		t.Fatalf("in use: %s/%s", kept.Phase, kept.ErrorCode)
	}
	delete(ef.part.path, "intruder")
	wantStatus(t, ef.call(t, userMover, http.MethodPost, path+"/delete-now", nil), http.StatusAccepted, "delete-now")
	ef.svc.engine.wg.Wait()
	if !ef.oldCopyGone(it) || !slices.Contains(ef.audit.actions(), AuditActionOldCopyDeleted) {
		t.Fatal("delete-now did not delete with its audit row")
	}
}

func TestMoveRoutesRefuseInDemoMode(t *testing.T) {
	ef := newEngineFixture(t, "a")
	sudo := true
	newMoveRoutes(t, ef, &sudo)
	ef.demo = true
	rec := ef.call(t, userMover, http.MethodPost, envAgent+"/moves", startBody())
	wantStatus(t, rec, http.StatusConflict, "demo start")
	if codeOf(t, rec) != string(ErrDataRootDemoMode) {
		t.Fatalf("code = %s", codeOf(t, rec))
	}
	ef.svc.Reconcile(context.Background())
}
