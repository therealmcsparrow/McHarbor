// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { StandbyBanner } from './components/StandbyBanner';
import { EncryptionKeyBanner } from './components/EncryptionKeyBanner';

const BANNER_CLASS = 'mx-4 mt-3';

export function StandbyShellBanner() {
  return <StandbyBanner className={BANNER_CLASS} />;
}

export function EncryptionKeyShellBanner() {
  return <EncryptionKeyBanner className={BANNER_CLASS} />;
}
