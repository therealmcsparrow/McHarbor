// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package dataroot

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
)

func browseBody(t *testing.T, f *routeFixture) BrowseBody {
	t.Helper()
	var in BrowseBody
	if err := json.Unmarshal(f.link.bodies[OpBrowse], &in); err != nil {
		t.Fatal(err)
	}
	return in
}

func TestBrowseNeedsTheBrowseKeyOnThatEnvironment(t *testing.T) {
	f := newRouteFixture(t)
	f.link.browse = map[string]BrowseResult{"/srv": {Path: "/srv", Parent: "/", Entries: []BrowseEntry{{Name: "data"}}}}

	wantStatus(t, f.call(t, userView, http.MethodGet, envAgent+"/browse?path=/srv", nil), http.StatusForbidden, "environments.view alone")
	wantStatus(t, f.call(t, userPick, http.MethodGet, envTCP+"/browse?path=/srv", nil), http.StatusForbidden, "a grant on another environment")
	if calls := f.link.opCalls(); len(calls) != 0 {
		t.Fatalf("a refused browse reached the agent: %v", calls)
	}

	rec := f.call(t, userPick, http.MethodGet, envAgent+"/browse?path=/srv", nil)
	wantStatus(t, rec, http.StatusOK, "data_root.browse on the environment")
	var out struct {
		Data BrowseResult `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Data.Path != "/srv" || len(out.Data.Entries) != 1 || out.Data.Entries[0].Name != "data" {
		t.Fatalf("browse = %+v", out.Data)
	}
}

func TestBrowseOpensTheDataRootThenSlash(t *testing.T) {
	f := newRouteFixture(t)
	f.link.browse = map[string]BrowseResult{"/": {Path: "/"}, "/srv/data": {Path: "/srv/data", Parent: "/srv"}}

	wantStatus(t, f.call(t, userPick, http.MethodGet, envAgent+"/browse", nil), http.StatusOK, "no root set")
	if got := browseBody(t, f).Path; got != "/" {
		t.Fatalf("empty path with no root browsed %q, want /", got)
	}
	if _, err := f.svc.store.Put(context.Background(), envAgent, "/srv/data", 24); err != nil {
		t.Fatal(err)
	}
	wantStatus(t, f.call(t, userPick, http.MethodGet, envAgent+"/browse", nil), http.StatusOK, "root set")
	if got := browseBody(t, f).Path; got != "/srv/data" {
		t.Fatalf("empty path with a root browsed %q, want /srv/data", got)
	}
}

func TestBrowseRefusalsUseThePickerCodes(t *testing.T) {
	f := newRouteFixture(t)
	f.link.browse = map[string]BrowseResult{}

	rec := f.call(t, userPick, http.MethodGet, envAgent+"/browse?path=/gone", nil)
	wantStatus(t, rec, http.StatusConflict, "missing folder")
	if got := codeOf(t, rec); got != string(ErrDataRootBrowseMissing) {
		t.Fatalf("missing folder code = %s", got)
	}

	rec = f.call(t, userPick, http.MethodGet, envAgent+"/browse?path=srv", nil)
	wantStatus(t, rec, http.StatusBadRequest, "relative path")
	if got := codeOf(t, rec); got != string(ErrDataRootNotAbsolute) {
		t.Fatalf("relative path code = %s", got)
	}

	// An agent older than the op answers unsupported for it.
	f.link.browse = nil
	rec = f.call(t, userPick, http.MethodGet, envAgent+"/browse?path=/srv", nil)
	wantStatus(t, rec, http.StatusConflict, "old agent")
	if got := codeOf(t, rec); got != string(ErrDataRootBrowseUnavailable) {
		t.Fatalf("old agent code = %s", got)
	}
}
