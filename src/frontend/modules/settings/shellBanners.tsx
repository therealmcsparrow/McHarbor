// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { LicenseBanner } from './license/components/LicenseBanner';
import { DemoModeBanner } from './demo/components/DemoModeBanner';
import { SuppressedInDemo } from './demo/components/SuppressedInDemo';

const BANNER_CLASS = 'mx-4 mt-3';

// Licensing speaks from the shell rather than from one page: an install that is over its
// entitlement is over it wherever the user is standing. It renders nothing while healthy.
export function LicenseShellBanner() {
  return (
    <SuppressedInDemo>
      <LicenseBanner className={BANNER_CLASS} />
    </SuppressedInDemo>
  );
}

export function DemoModeShellBanner() {
  return <DemoModeBanner className={BANNER_CLASS} />;
}
