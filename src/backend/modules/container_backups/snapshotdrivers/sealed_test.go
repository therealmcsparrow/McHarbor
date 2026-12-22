// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package snapshotdrivers

import (
	"context"
	"errors"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/snapshot"
)

// TestSnapshotDriversRefuseSealed guards that no builtin driver freezes a sealed secret volume:
// a snapshot is a plaintext copy outside the backup key, so it is refused before any driver runs.
func TestSnapshotDriversRefuseSealed(t *testing.T) {
	s := New(nil)
	for _, target := range []string{
		"/var/lib/docker/volumes/mcharbor-secrets-d4k2owner/_data",
		"tank/docker/volumes/mcharbor-secrets-d4k2owner",
		"/var/lib/mcharbor-sealed/mcharbor-secrets-stack1",
	} {
		for _, driver := range []string{DriverZFS, DriverBtrfs, DriverLVM, DriverVSS} {
			_, _, err := s.CreateWithPaths(context.Background(), "env1", driver, snapshot.SnapshotCreateRequest{
				Targets: []string{"/srv/data", target},
			})
			if !errors.Is(err, ErrSealedTarget) {
				t.Fatalf("%s %s: want ErrSealedTarget, got %v", driver, target, err)
			}
		}
	}
	if err := refuseSealedTargets([]string{"/srv/data", "tank/apps", "/var/lib/docker/volumes/mcharbor-secretsx/_data"}); err != nil {
		t.Fatalf("plain targets refused: %v", err)
	}
}
