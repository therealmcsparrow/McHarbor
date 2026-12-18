// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import type { EncryptionStatus } from './useEncryption';

export type BlockKey = 'blocked.pendingSwitch' | 'blocked.runActive' | 'blocked.noRing';

/** Why rotate and re-encrypt would be refused right now; mirrors the 409s the backend answers with. */
export function blockKeyFor(enc: EncryptionStatus): BlockKey | null {
  if (enc.pendingSwitch) return 'blocked.pendingSwitch';
  if (!enc.ringLoaded) return 'blocked.noRing';
  if (enc.runActive) return 'blocked.runActive';
  return null;
}
