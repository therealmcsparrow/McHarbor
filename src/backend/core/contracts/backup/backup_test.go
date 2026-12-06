// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package backup_test

import (
	"context"
	"errors"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/contracts/backup"
	"github.com/therealmcsparrow/mcharbor/core/module"
)

type stubLookup struct {
	plan string
	ok   bool
	err  error
}

func (s stubLookup) PlanFor(context.Context, string, string) (string, bool, error) {
	return s.plan, s.ok, s.err
}

func TestPlanOfNilLookupMeansNoPlan(t *testing.T) {
	id, ok, err := backup.PlanOf(t.Context(), nil, "env-1", "c1")
	if id != "" || ok || err != nil {
		t.Fatalf("a nil lookup must mean no plan, got %q %v %v", id, ok, err)
	}
}

func TestPlanOfPassesTheLookupThrough(t *testing.T) {
	id, ok, err := backup.PlanOf(t.Context(), stubLookup{plan: "p1", ok: true}, "env-1", "c1")
	if id != "p1" || !ok || err != nil {
		t.Fatalf("got %q %v %v", id, ok, err)
	}
	boom := errors.New("boom")
	if _, _, err := backup.PlanOf(t.Context(), stubLookup{err: boom}, "env-1", "c1"); !errors.Is(err, boom) {
		t.Fatalf("a lookup error must surface, got %v", err)
	}
}

func TestMissingRequiredPlanLookupIsANamedError(t *testing.T) {
	h := module.NewHost()
	if err := h.Add(module.New("engine", func(r module.Registrar) error {
		module.Require(r, backup.PlanLookupKey)
		return nil
	})); err != nil {
		t.Fatal(err)
	}
	_, err := h.Plan()
	var missing *module.MissingProviderError
	if !errors.As(err, &missing) {
		t.Fatalf("want *MissingProviderError, got %v", err)
	}
	if missing.Key != backup.PlanLookupKey.Name() {
		t.Fatalf("the error must name the key, got %+v", missing)
	}
}
