// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package snapshotdrivers

import (
	"errors"
	"fmt"
	"strings"

	coredocker "github.com/therealmcsparrow/mcharbor/core/docker"
)

// ErrSealedTarget refuses a snapshot target that is a sealed secret volume: a snapshot is a
// plaintext copy outside the backup key, so sealed volumes reach backups only encrypted.
var ErrSealedTarget = errors.New("a sealed secret volume cannot be snapshotted")

// refuseSealedTargets returns ErrSealedTarget when any target path names a sealed volume, which
// lives under its volume name whether it is a Docker volume folder, a dataset or the sealed root.
func refuseSealedTargets(targets []string) error {
	for _, target := range targets {
		for _, segment := range strings.FieldsFunc(target, func(r rune) bool { return r == '/' || r == '\\' }) {
			if coredocker.IsSecretVolumeName(segment) {
				return fmt.Errorf("snapshot target %q: %w", target, ErrSealedTarget)
			}
		}
	}
	return nil
}
