// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package bootstrap

import (
	"errors"
	"fmt"
	"testing"

	"github.com/therealmcsparrow/mcharbor/modules/containers"
	"github.com/therealmcsparrow/mcharbor/modules/updates"
)

func TestRolledBackMapsTheHealthGateRefusal(t *testing.T) {
	restored := &containers.HealthGateError{Result: containers.HealthResult{Outcome: containers.HealthExited, Detail: "exited with code 1"}}
	var rb *updates.RolledBackError
	if !errors.As(rolledBack(fmt.Errorf("recreate: %w", restored)), &rb) || rb.Outcome != "exited" || !rb.Restored || rb.Detail != "exited with code 1" {
		t.Fatalf("a restored rollback must reach the runner as one, got %+v", rb)
	}

	failed := &containers.HealthGateError{Result: containers.HealthResult{Outcome: containers.HealthTimeout}, RestoreErr: errors.New("name in use")}
	if !errors.As(rolledBack(failed), &rb) || rb.Restored || rb.RestoreError != "name in use" {
		t.Fatalf("a failed restore must say so, got %+v", rb)
	}

	plain := errors.New("pull failed")
	if got := rolledBack(plain); !errors.Is(got, plain) {
		t.Fatalf("any other error passes through, got %v", got)
	}
}
