// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"errors"
	"testing"
)

func TestPoolUnknownMapsToPoolRequired(t *testing.T) {
	err := poolUnknownRefusal([]byte(`{"error":"compute: this host has no registered storage pool by that id","errorCode":"pool_unknown"}`))
	var field *validationError
	if !errors.As(err, &field) || field.code != codePoolRequired {
		t.Fatalf("pool_unknown = %v, want the pool_required validation error", err)
	}
	for _, other := range []string{``, `{"errorCode":"escalated_to_hard_stop"}`, `{"error":"pool_unknown"}`, `not json`} {
		if got := poolUnknownRefusal([]byte(other)); got != nil {
			t.Errorf("%q mapped to %v", other, got)
		}
	}
}
