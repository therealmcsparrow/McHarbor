// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { describe, expect, it } from 'vitest';
import { ALL_PERMISSION_KEYS, PERM } from './permissionKeys';

// The sealed-mount routes gate on these exact keys; a renamed backend key must fail here before a
// frontend gate silently checks a key nobody holds.
describe('sealed secret mount permissions', () => {
  it('mirrors secrets.mount.view, the environment-scoped view key', () => {
    expect(PERM.SECRETS_MOUNT_VIEW).toBe('secrets.mount.view');
    expect(ALL_PERMISSION_KEYS).toContain('secrets.mount.view');
  });

  it('mirrors secrets.backup_key.manage, the global backup passphrase key', () => {
    expect(PERM.SECRETS_BACKUP_KEY_MANAGE).toBe('secrets.backup_key.manage');
    expect(ALL_PERMISSION_KEYS).toContain('secrets.backup_key.manage');
  });

  it('mirrors secrets.sealed_storage.manage, the global storage-mode key', () => {
    expect(PERM.SECRETS_SEALED_STORAGE_MANAGE).toBe('secrets.sealed_storage.manage');
    expect(ALL_PERMISSION_KEYS).toContain('secrets.sealed_storage.manage');
  });
});
