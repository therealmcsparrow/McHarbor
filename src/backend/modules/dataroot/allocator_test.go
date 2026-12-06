// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package dataroot

import (
	"context"
	"errors"
	"strings"
	"testing"

	dr "github.com/therealmcsparrow/mcharbor/core/contracts/dataroot"
)

func newAllocator(t *testing.T) (*resolver, *[]string) {
	t.Helper()
	store, _ := newTestStore(t)
	if _, err := store.Put(context.Background(), "env-1", "/srv/data", 24); err != nil {
		t.Fatal(err)
	}
	var made []string
	return &resolver{store: store, mkdir: func(_ context.Context, _, root, name string) error {
		made = append(made, root+"/"+name)
		return nil
	}}, &made
}

func TestAllocatorRefusesReservedAndInvalidNames(t *testing.T) {
	r, made := newAllocator(t)
	for _, name := range []string{"compute", "Compute", ".mcharbor", ".mcharbor-probe-x", ".mcharbor.journal"} {
		_, err := r.Allocate(context.Background(), "env-1", dr.Allocation{Name: name, Kind: "stack", Ref: name})
		if !errors.Is(err, ErrReservedName) || !errors.Is(err, dr.ErrNameTaken) {
			t.Fatalf("%q: err = %v, want a reserved-name refusal that also matches dr.ErrNameTaken", name, err)
		}
	}
	for _, name := range []string{"", ".", "..", "a/b", `a\b`, "../etc", "x\x00y", strings.Repeat("a", 256)} {
		if _, err := r.Allocate(context.Background(), "env-1", dr.Allocation{Name: name, Kind: "stack"}); !errors.Is(err, ErrInvalidName) {
			t.Fatalf("%q: err = %v, want ErrInvalidName", name, err)
		}
	}
	if len(*made) != 0 {
		t.Fatalf("a refused name reached the host: %v", *made)
	}
}

func TestAllocatorRefusesALiveOwnerAndReusesAReleasedSameKind(t *testing.T) {
	r, made := newAllocator(t)
	ctx := context.Background()
	p, err := r.Allocate(ctx, "env-1", dr.Allocation{Name: "web", Kind: "stack", Ref: "web"})
	if err != nil || p != "/srv/data/web" {
		t.Fatalf("first claim = %q, %v", p, err)
	}
	if _, err := r.Allocate(ctx, "env-1", dr.Allocation{Name: "web", Kind: "container", Ref: "c1"}); !errors.Is(err, dr.ErrNameTaken) {
		t.Fatalf("a live owner must refuse with dr.ErrNameTaken, got %v", err)
	}
	if _, err := r.store.Release(ctx, "env-1", "web"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Allocate(ctx, "env-1", dr.Allocation{Name: "web", Kind: "container", Ref: "c1"}); !errors.Is(err, dr.ErrNameTaken) {
		t.Fatalf("a released folder of another kind must refuse, got %v", err)
	}
	if p, err := r.Allocate(ctx, "env-1", dr.Allocation{Name: "web", Kind: "stack", Ref: "web2"}); err != nil || p != "/srv/data/web" {
		t.Fatalf("a released folder of the same kind must be reused, got %q, %v", p, err)
	}
	if len(*made) != 2 {
		t.Fatalf("mkdir calls = %v, want one per successful claim", *made)
	}
}

func TestAllocatorWithoutARootAllocatesNothing(t *testing.T) {
	store, _ := newTestStore(t)
	r := &resolver{store: store, mkdir: func(context.Context, string, string, string) error {
		t.Fatal("mkdir without a root")
		return nil
	}}
	if _, err := r.Allocate(context.Background(), "env-1", dr.Allocation{Name: "web", Kind: "stack"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
	p, ok, err := dr.AllocateIn(context.Background(), r, "env-1", dr.Allocation{Name: "web", Kind: "stack"})
	if p != "" || ok || err != nil {
		t.Fatalf("AllocateIn without a root = %q %v %v", p, ok, err)
	}
}

// TestResolverReleaseFreesTheNameForTheSameKindOnly is the contract's Release: idempotent, a
// no-op for another kind or an unknown name, and the freed name is reusable by the same kind.
func TestResolverReleaseFreesTheNameForTheSameKindOnly(t *testing.T) {
	r, _ := newAllocator(t)
	ctx := context.Background()
	if _, err := r.Allocate(ctx, "env-1", dr.Allocation{Name: "web", Kind: "container", Ref: "web"}); err != nil {
		t.Fatal(err)
	}
	if err := r.Release(ctx, "env-1", "stack", "web"); err != nil {
		t.Fatalf("another kind's release must be a no-op, got %v", err)
	}
	if _, err := r.Allocate(ctx, "env-1", dr.Allocation{Name: "web", Kind: "container", Ref: "web2"}); !errors.Is(err, dr.ErrNameTaken) {
		t.Fatalf("a release by another kind must leave the owner live, got %v", err)
	}
	for range 2 {
		if err := r.Release(ctx, "env-1", "container", "web"); err != nil {
			t.Fatalf("release must be idempotent, got %v", err)
		}
	}
	if err := r.Release(ctx, "env-1", "container", "never-claimed"); err != nil {
		t.Fatalf("releasing an unknown name must be a no-op, got %v", err)
	}
	if p, err := r.Allocate(ctx, "env-1", dr.Allocation{Name: "web", Kind: "container", Ref: "web3"}); err != nil || p != "/srv/data/web" {
		t.Fatalf("a released name must be reusable by the same kind, got %q, %v", p, err)
	}
}
