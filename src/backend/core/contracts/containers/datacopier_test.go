// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package containers_test

import (
	"context"
	"errors"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/contracts/containers"
	"github.com/therealmcsparrow/mcharbor/core/module"
)

func TestDataCopierAndMoverAreOptionalAndAbsentWithoutProvider(t *testing.T) {
	h := module.NewHost()
	var copier, mover bool
	if err := h.Add(module.New("consumer", func(r module.Registrar) error {
		module.Optional(r, containers.DataCopierKey)
		module.Optional(r, containers.ContainerMoverKey)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			_, copier = module.Lookup(s, containers.DataCopierKey)
			_, mover = module.Lookup(s, containers.ContainerMoverKey)
			return nil
		})
		return nil
	})); err != nil {
		t.Fatal(err)
	}
	if err := h.Boot(t.Context()); err != nil {
		t.Fatalf("an optional consumer must boot without the containers module: %v", err)
	}
	if copier || mover {
		t.Fatal("no provider was supplied, Lookup must report absence")
	}
}

func TestRequiredDataCopierWithoutProviderIsANamedError(t *testing.T) {
	h := module.NewHost()
	if err := h.Add(module.New("consumer", func(r module.Registrar) error {
		module.Require(r, containers.DataCopierKey)
		return nil
	})); err != nil {
		t.Fatal(err)
	}
	_, err := h.Plan()
	var missing *module.MissingProviderError
	if !errors.As(err, &missing) {
		t.Fatalf("want *MissingProviderError, got %v", err)
	}
}
