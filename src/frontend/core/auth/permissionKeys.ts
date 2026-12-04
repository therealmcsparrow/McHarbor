// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

/**
 * The permission keys a gate may name. `PERM` is generated from the backend
 * catalog (core/rbac plus every module's permissions.go) into
 * permissionKeys.gen.ts by `node scripts/rbac/gen-permission-keys.mjs`; a Go
 * test in src/backend/cmd/permdump fails when that file is stale.
 */
import { PERM } from './permissionKeys.gen';

export { PERM };

export type PermissionKey = (typeof PERM)[keyof typeof PERM];

/** Every key, in catalog order, for iterating the whole set (e.g. the role-editor matrix). */
export const ALL_PERMISSION_KEYS: readonly PermissionKey[] = Object.values(PERM);
