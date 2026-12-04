// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useCallback } from 'react';
import { useTranslation } from 'react-i18next';
import { ALL_PERMISSION_KEYS } from '@core/auth/permissionKeys';
import { usePermissionCatalog, type PermissionCatalogEntry } from '@core/auth/usePermission';

/** Matches `PluginCategoryPrefix` in src/backend/modules/approvals/categories.go. */
export const PLUGIN_CATEGORY_PREFIX = 'plugin:';

const HOST_KEYS: ReadonlySet<string> = new Set(ALL_PERMISSION_KEYS);

/**
 * The installed plugins' declared permission keys: the catalog merges them in under the
 * plugin's slug, and `PERM` is generated from the host's own catalog, so what it lacks
 * belongs to a plugin. The host never names one.
 */
export function pluginPermissionEntries(catalog: readonly PermissionCatalogEntry[] | undefined) {
  return (catalog ?? []).filter((e) => !HOST_KEYS.has(e.key)).sort((a, b) => a.key.localeCompare(b.key));
}

/** Turns an approval category into its operator-facing label, for host and plugin categories alike. */
export function useApprovalCategoryLabel() {
  const { t } = useTranslation('security');
  const catalog = usePermissionCatalog();
  return useCallback(
    (category: string) => {
      if (!category.startsWith(PLUGIN_CATEGORY_PREFIX)) return t(`governance.categories.${category}`);
      const key = category.slice(PLUGIN_CATEGORY_PREFIX.length);
      const entry = catalog.data?.find((e) => e.key === key);
      if (!entry) return t('governance.rules.pluginCategoryUnknown', { key });
      return t('governance.rules.pluginCategory', { plugin: entry.category, action: entry.description || entry.key });
    },
    [catalog.data, t],
  );
}
