// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { defineModule } from '@core/module/defineModule';

// Stub: add routes ({ path, page: lazy(() => import('./pages/...')) }) and nav entries; gate each
// with PERM.<KEY> after node scripts/rbac/gen-permission-keys.mjs, and add its i18n keys in all six locales.
export default defineModule({
  id: 'encryptionkeys',
});
