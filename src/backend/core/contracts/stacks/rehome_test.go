// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks_test

import (
	"errors"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/contracts/stacks"
	"github.com/therealmcsparrow/mcharbor/core/module"
)

func TestRequiredRehomerWithoutProviderIsANamedError(t *testing.T) {
	h := module.NewHost()
	if err := h.Add(module.New("consumer", func(r module.Registrar) error {
		module.Require(r, stacks.RehomerKey)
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
