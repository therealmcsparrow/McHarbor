// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package containers

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/moby/moby/api/types/container"

	dr "github.com/therealmcsparrow/mcharbor/core/contracts/dataroot"
)

type fakeRoot struct {
	root     dr.Root
	allocs   []dr.Allocation
	err      error
	live     map[string]bool
	released []string
}

func (f *fakeRoot) Root(context.Context, string) (dr.Root, error) { return f.root, nil }

func (f *fakeRoot) Allocate(_ context.Context, _ string, a dr.Allocation) (string, error) {
	f.allocs = append(f.allocs, a)
	if f.err != nil {
		return "", f.err
	}
	if f.live[a.Kind+"/"+a.Name] {
		return "", dr.ErrNameTaken
	}
	if f.live == nil {
		f.live = map[string]bool{}
	}
	f.live[a.Kind+"/"+a.Name] = true
	return f.root.Path + "/" + a.Name, nil
}

func (f *fakeRoot) Release(_ context.Context, _ string, kind, name string) error {
	f.released = append(f.released, kind+"/"+name)
	delete(f.live, kind+"/"+name)
	return nil
}

func rooted() *fakeRoot { return &fakeRoot{root: dr.Root{Path: "/srv/r", Set: true}} }

// TestDefaultBindsResolveUnderTheRoot is AC 7: <root>/<container>/<sub>:<target>, explicit
// binds untouched and first, and the label recording which root the folder came from.
func TestDefaultBindsResolveUnderTheRoot(t *testing.T) {
	res := rooted()
	in := CreateRequest{
		Name: "web", Image: "i",
		HostConfig:   &container.HostConfig{Binds: append(make([]string, 0, 4), "/srv/media:/media:ro")},
		DefaultBinds: []DefaultBind{{Sub: "config", Target: "/config"}, {Sub: "var-lib-data", Target: "/var/lib/data", ReadOnly: true}},
	}
	out, err := applyDefaultBinds(context.Background(), res, "env1", in)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"/srv/media:/media:ro", "/srv/r/web/config:/config", "/srv/r/web/var-lib-data:/var/lib/data:ro"}
	if out.Labels[dataRootNameLabel] != "web" {
		t.Fatalf("the allocation name label is missing: %v", out.Labels)
	}
	if !reflect.DeepEqual(out.HostConfig.Binds, want) {
		t.Fatalf("binds = %v, want %v", out.HostConfig.Binds, want)
	}
	if out.Labels[dataRootLabel] != "/srv/r" {
		t.Fatalf("labels = %v", out.Labels)
	}
	if w := []dr.Allocation{{Name: "web", Kind: "container", Ref: "web"}}; !reflect.DeepEqual(res.allocs, w) {
		t.Fatalf("allocations = %+v", res.allocs)
	}
	if len(in.HostConfig.Binds) != 1 || in.Labels != nil {
		t.Fatal("the caller's request was mutated")
	}
	if in.HostConfig.Binds[:2][1] != "" {
		t.Fatal("the caller's bind slice was written through its spare capacity")
	}
}

// TestNoDefaultBindsLeavesTheRequestAlone is the no-root identity: nothing is claimed and
// nothing is added.
func TestNoDefaultBindsLeavesTheRequestAlone(t *testing.T) {
	res := rooted()
	in := CreateRequest{Name: "web", Image: "i"}
	out, err := applyDefaultBinds(context.Background(), res, "env1", in)
	if err != nil || !reflect.DeepEqual(out, in) || len(res.allocs) != 0 {
		t.Fatalf("out %+v err %v allocs %v", out, err, res.allocs)
	}
}

func TestDefaultBindsNeedARoot(t *testing.T) {
	in := CreateRequest{Name: "web", DefaultBinds: []DefaultBind{{Sub: "c", Target: "/c"}}}
	for name, res := range map[string]dr.Resolver{"nil": nil, "unset": &fakeRoot{}} {
		t.Run(name, func(t *testing.T) {
			if _, err := applyDefaultBinds(context.Background(), res, "env1", in); !errors.Is(err, errDataRootNotSet) {
				t.Fatalf("err = %v", err)
			}
		})
	}
}

func TestDefaultBindsRefuseUnsafeInput(t *testing.T) {
	cases := map[string]CreateRequest{
		"escaping sub":     {Name: "web", DefaultBinds: []DefaultBind{{Sub: "../etc", Target: "/c"}}},
		"absolute sub":     {Name: "web", DefaultBinds: []DefaultBind{{Sub: "/etc", Target: "/c"}}},
		"empty sub":        {Name: "web", DefaultBinds: []DefaultBind{{Sub: "", Target: "/c"}}},
		"relative target":  {Name: "web", DefaultBinds: []DefaultBind{{Sub: "c", Target: "c"}}},
		"colon in target":  {Name: "web", DefaultBinds: []DefaultBind{{Sub: "c", Target: "/c:/etc"}}},
		"colon in sub":     {Name: "web", DefaultBinds: []DefaultBind{{Sub: "c:/etc", Target: "/c"}}},
		"comma in sub":     {Name: "web", DefaultBinds: []DefaultBind{{Sub: "c,ro", Target: "/c"}}},
		"space in sub":     {Name: "web", DefaultBinds: []DefaultBind{{Sub: "c d", Target: "/c"}}},
		"dollar in sub":    {Name: "web", DefaultBinds: []DefaultBind{{Sub: "${HOME}", Target: "/c"}}},
		"newline in sub":   {Name: "web", DefaultBinds: []DefaultBind{{Sub: "c\nd", Target: "/c"}}},
		"duplicate target": {Name: "web", DefaultBinds: []DefaultBind{{Sub: "a", Target: "/c"}, {Sub: "b", Target: "/c"}}},
		"no name":          {DefaultBinds: []DefaultBind{{Sub: "c", Target: "/c"}}},
		"path-like name":   {Name: "../x", DefaultBinds: []DefaultBind{{Sub: "c", Target: "/c"}}},
	}
	for name, in := range cases {
		t.Run(name, func(t *testing.T) {
			res := rooted()
			if _, err := applyDefaultBinds(context.Background(), res, "env1", in); !errors.Is(err, errDefaultBindInvalid) {
				t.Fatalf("err = %v, want errDefaultBindInvalid", err)
			}
			if len(res.allocs) != 0 {
				t.Fatal("claimed a folder for an invalid request")
			}
		})
	}
}

func TestDefaultBindsSurfaceANameClash(t *testing.T) {
	res := rooted()
	res.err = dr.ErrNameTaken
	in := CreateRequest{Name: "web", DefaultBinds: []DefaultBind{{Sub: "c", Target: "/c"}}}
	if _, err := applyDefaultBinds(context.Background(), res, "env1", in); !errors.Is(err, dr.ErrNameTaken) {
		t.Fatalf("err = %v", err)
	}
}

func TestWriteDataRootErrorMapsTheStatuses(t *testing.T) {
	for _, tc := range []struct {
		err    error
		status int
		code   string
	}{
		{dr.ErrNameTaken, http.StatusConflict, string(ErrDataRootNameTaken)},
		{errDataRootNotSet, http.StatusBadRequest, string(ErrDataRootNotSet)},
		{errDefaultBindInvalid, http.StatusBadRequest, string(ErrDataRootInvalidBind)},
	} {
		rec := httptest.NewRecorder()
		if !writeDataRootError(rec, httptest.NewRequest(http.MethodPost, "/containers", nil), tc.err) {
			t.Fatalf("%v not handled", tc.err)
		}
		if rec.Code != tc.status || !strings.Contains(rec.Body.String(), tc.code) {
			t.Fatalf("%v -> %d %s", tc.err, rec.Code, rec.Body.String())
		}
	}
	if writeDataRootError(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/", nil), errors.New("other")) {
		t.Fatal("an unrelated error was handled")
	}
}
