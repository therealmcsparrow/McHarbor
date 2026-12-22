// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package container_backups

import "github.com/therealmcsparrow/mcharbor/core/unseal"

// The scheduled job reads stored secrets, so it waits for the unseal instead of failing every tick.
func init() { unseal.HoldWhileSealed("container-backup-scheduler") }
