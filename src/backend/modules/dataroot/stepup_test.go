// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package dataroot

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	approvalsc "github.com/therealmcsparrow/mcharbor/core/contracts/approvals"
	dr "github.com/therealmcsparrow/mcharbor/core/contracts/dataroot"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

// fakeParker records parks and answers each replay spend from spend.
type fakeParker struct {
	mu       sync.Mutex
	parks    []approvalsc.Parking
	spends   []string
	spendErr error
	spend    func() bool
}

func (p *fakeParker) Park(_ context.Context, in approvalsc.Parking) (approvalsc.Parked, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.parks = append(p.parks, in)
	return approvalsc.Parked{ID: "ap-1", RequiredApprovers: 1, ExpiresAt: time.Date(2026, 12, 20, 16, 0, 0, 0, time.UTC), Created: true}, nil
}

func (p *fakeParker) ConsumeStepUpReplay(_ context.Context, scope, method, path string) (bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.spends = append(p.spends, scope+" "+method+" "+path)
	if p.spendErr != nil {
		return false, p.spendErr
	}
	return p.spend != nil && p.spend(), nil
}

func (p *fakeParker) counts() (parks, spends int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.parks), len(p.spends)
}

// moverKey is an API key of userMover carrying both keys the move routes demand.
var moverKey = &rbac.APIKeyPrincipal{KeyID: "key-1", Name: "ci", Scopes: []rbac.Permission{rbac.PermEnvironmentsManage, PermDataRootMove}}

// callAs serves one request whose context carries user, and optionally an API key and a replay marker.
func callAs(t *testing.T, ef *engineFixture, user string, key *rbac.APIKeyPrincipal, marker *approvalsc.StepUpReplay, method, path string, body []byte) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, "/api/data-root/"+path, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	ctx := context.WithValue(req.Context(), auth.UserContextKey, &auth.User{ID: user, Username: user})
	if key != nil {
		ctx = rbac.WithAPIKey(ctx, key)
	}
	if marker != nil {
		ctx = approvalsc.WithStepUpReplay(ctx, *marker)
	}
	rec := httptest.NewRecorder()
	ef.router.ServeHTTP(rec, req.WithContext(ctx))
	return rec
}

func startJSON(t *testing.T) []byte {
	t.Helper()
	b, err := json.Marshal(startBody())
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func movesOf(t *testing.T, ef *engineFixture) int {
	t.Helper()
	moves, _, err := ef.svc.Moves(context.Background(), envAgent, 1, 25, i18n.EN)
	if err != nil {
		t.Fatal(err)
	}
	return len(moves)
}

func TestAPIKeyMoveStartIsParkedForApprovalNotRefused(t *testing.T) {
	ef := newEngineFixture(t, "a")
	sudo := false
	newMoveRoutes(t, ef, &sudo)
	parker := &fakeParker{}
	ef.svc.parker = parker
	body := startJSON(t)

	rec := callAs(t, ef, userMover, moverKey, nil, http.MethodPost, envAgent+"/moves", body)
	wantStatus(t, rec, http.StatusAccepted, "move start from an API key")
	if got := codeOf(t, rec); got != string(ErrDataRootStepUpParked) {
		t.Fatalf("code = %s, want %s", got, ErrDataRootStepUpParked)
	}
	var out struct {
		Data Parked `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Data.ApprovalID != "ap-1" || out.Data.Reason != ReasonApprovalRequired || out.Data.StepUpScope != dr.SudoScopeMove {
		t.Fatalf("parked data = %+v", out.Data)
	}
	if len(parker.parks) != 1 {
		t.Fatalf("parks = %d, want 1", len(parker.parks))
	}
	p := parker.parks[0]
	if p.Scope != dr.SudoScopeMove || p.Method != http.MethodPost || p.Path != "/api/data-root/"+envAgent+"/moves?env="+envAgent ||
		!bytes.Equal(p.Body, body) || p.APIKeyID != moverKey.KeyID || p.RequesterID != userMover ||
		p.ApproverPermission != string(PermDataRootMove) || p.EnvironmentID != envAgent || p.ResourceName != newRoot {
		t.Fatalf("parking = %+v", p)
	}
	if got := storedRoot(t, ef.routeFixture, envAgent); got != oldRoot || movesOf(t, ef) != 0 {
		t.Fatal("a parked move start changed the root or started a move")
	}
}

func TestAPIKeyCookieBesideTheKeyIsNoStepUpWindow(t *testing.T) {
	ef := newEngineFixture(t, "a")
	sudo := true // the session cookie riding beside the key holds a window
	newMoveRoutes(t, ef, &sudo)
	parker := &fakeParker{}
	ef.svc.parker = parker
	wantStatus(t, callAs(t, ef, userMover, moverKey, nil, http.MethodPost, envAgent+"/moves", startJSON(t)), http.StatusAccepted, "start")
	if parks, _ := parker.counts(); parks != 1 || movesOf(t, ef) != 0 {
		t.Fatal("an API key ran a move on a cookie's step-up window instead of being parked")
	}
}

func TestAPIKeyWithoutApprovalsModuleIsStillRefused(t *testing.T) {
	ef := newEngineFixture(t, "a")
	sudo := false
	newMoveRoutes(t, ef, &sudo)
	rec := callAs(t, ef, userMover, moverKey, nil, http.MethodPost, envAgent+"/moves", startJSON(t))
	wantStatus(t, rec, http.StatusForbidden, "no parker linked")
	if codeOf(t, rec) != string(i18n.ErrSudoRequired) {
		t.Fatalf("code = %s", codeOf(t, rec))
	}
}

func TestSessionStepUpPathIsUnchanged(t *testing.T) {
	ef := newEngineFixture(t, "a")
	sudo := false
	newMoveRoutes(t, ef, &sudo)
	parker := &fakeParker{}
	ef.svc.parker = parker
	rec := callAs(t, ef, userMover, nil, nil, http.MethodPost, envAgent+"/moves", startJSON(t))
	wantStatus(t, rec, http.StatusForbidden, "session without a window")
	if codeOf(t, rec) != string(i18n.ErrSudoRequired) {
		t.Fatalf("code = %s", codeOf(t, rec))
	}
	if parks, _ := parker.counts(); parks != 0 {
		t.Fatal("a browser session was parked instead of asked to step up")
	}
	sudo = true
	wantStatus(t, callAs(t, ef, userMover, nil, nil, http.MethodPost, envAgent+"/moves", startJSON(t)), http.StatusAccepted, "session with a window")
	if parks, spends := parker.counts(); parks != 0 || spends != 0 || movesOf(t, ef) != 1 {
		t.Fatalf("parks=%d spends=%d moves=%d", parks, spends, movesOf(t, ef))
	}
}

func TestReplayMarkerRunsOnlyWhenItSpends(t *testing.T) {
	ef := newEngineFixture(t, "a")
	sudo := false
	newMoveRoutes(t, ef, &sudo)
	spendable := false
	parker := &fakeParker{spend: func() bool { return spendable }}
	ef.svc.parker = parker
	marker := &approvalsc.StepUpReplay{ApprovalID: "ap-1", Token: "t"}

	rec := callAs(t, ef, userMover, moverKey, marker, http.MethodPost, envAgent+"/moves", startJSON(t))
	wantStatus(t, rec, http.StatusForbidden, "a marker that does not spend")
	if codeOf(t, rec) != string(i18n.ErrSudoRequired) || movesOf(t, ef) != 0 {
		t.Fatal("an unspendable marker ran the move or was parked again")
	}
	if parks, _ := parker.counts(); parks != 0 {
		t.Fatal("a replay was parked again")
	}

	spendable = true
	wantStatus(t, callAs(t, ef, userMover, moverKey, marker, http.MethodPost, envAgent+"/moves", startJSON(t)), http.StatusAccepted, "the approved replay")
	if movesOf(t, ef) != 1 {
		t.Fatal("the approved replay did not start the move")
	}
	want := dr.SudoScopeMove + " POST /api/data-root/" + envAgent + "/moves?env=" + envAgent
	if parker.spends[len(parker.spends)-1] != want {
		t.Fatalf("spend = %q, want %q", parker.spends[len(parker.spends)-1], want)
	}
}

func TestReplayStillMeetsTheRouteGatesAndDenies(t *testing.T) {
	ef := newEngineFixture(t, "a")
	sudo := false
	newMoveRoutes(t, ef, &sudo)
	parker := &fakeParker{spend: func() bool { return true }}
	ef.svc.parker = parker
	if _, err := ef.svc.db.Exec(`INSERT INTO user_permissions (id, user_id, permission_key, effect, granted_by) VALUES ('deny-1', ?, 'data_root.move', 'deny', 'admin')`, userMover); err != nil {
		t.Fatal(err)
	}
	marker := &approvalsc.StepUpReplay{ApprovalID: "ap-1", Token: "t"}
	wantStatus(t, callAs(t, ef, userMover, moverKey, marker, http.MethodPost, envAgent+"/moves", startJSON(t)), http.StatusForbidden, "replay of a user denied since")
	if _, spends := parker.counts(); spends != 0 || movesOf(t, ef) != 0 {
		t.Fatal("a per-user deny did not stop the replay before its marker was spent")
	}
}

func TestAPIKeyDeleteNowIsParked(t *testing.T) {
	ef := newEngineFixture(t, "a")
	sudo := true
	newMoveRoutes(t, ef, &sudo)
	m, it := inGrace(t, ef, 24)
	parker := &fakeParker{}
	ef.svc.parker = parker
	path := envAgent + "/moves/" + m.ID + "/items/" + it.ID + "/delete-now"
	rec := callAs(t, ef, userMover, moverKey, nil, http.MethodPost, path, nil)
	wantStatus(t, rec, http.StatusAccepted, "delete-now from an API key")
	if codeOf(t, rec) != string(ErrDataRootStepUpParked) || ef.oldCopyGone(it) {
		t.Fatal("delete-now from an API key was not parked")
	}
	if len(parker.parks) != 1 || parker.parks[0].Path != "/api/data-root/"+path+"?env="+envAgent || parker.parks[0].ResourceName != it.ID {
		t.Fatalf("parking = %+v", parker.parks)
	}
}
