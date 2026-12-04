// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useRef } from 'react';
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';

import { api } from '@core/api/client';
import { assertSuccess } from '@resources/utils/api-mutation';
import { pluginLoader } from '@core/plugins/loader';
import type { InstalledPlugin, PluginEntry } from '../types/plugins';
import { PLUGIN_QUERY_KEY } from './pluginQueryKey';

export { PLUGIN_QUERY_KEY };
export { useUninstallPreview, type UninstallPreview } from './useUninstallPreview';

export const SBOM_POLL_MS = 2000;
export const SBOM_MAX_POLLS = 5;

/** Returns the delay before the next catalog refetch, or false once nothing is pending or the poll budget is spent. */
export function nextCatalogPoll(entries: PluginEntry[] | undefined, polls: number): number | false {
  const pending = (entries ?? []).some((e) => e.sbom_state === 'pending');
  return pending && polls < SBOM_MAX_POLLS ? SBOM_POLL_MS : false;
}

// --- Catalog --------------------------------------------------------

// usePluginCatalog returns the browsable list of installable
// plugins served from the local catalog directory mounted into the
// container. The catalog is a pure read; an empty result renders
// the "no catalog configured" state in the UI (not an error).
export function usePluginCatalog() {
  // The host verifies SBOMs in the background and answers `pending` until it has, so the list is refetched
  // every 2 s while something visible is pending, at most 5 times.
  const polls = useRef(0);
  return useQuery({
    queryKey: [PLUGIN_QUERY_KEY, 'catalog'],
    queryFn: () => api.get<PluginEntry[]>('/appstore/plugins/catalog').then((r) => r.data ?? []),
    staleTime: 30_000,
    refetchInterval: (query) => {
      const next = nextCatalogPoll(query.state.data, polls.current);
      polls.current = next === false ? 0 : polls.current + 1;
      return next;
    },
  });
}

// --- Installed ------------------------------------------------------

export function useInstalledPlugins() {
  return useQuery({
    queryKey: [PLUGIN_QUERY_KEY, 'installed'],
    queryFn: () => api.get<InstalledPlugin[]>('/appstore/plugins/installed').then((r) => r.data ?? []),
  });
}

// --- Mutations ------------------------------------------------------

function refreshAll(qc: ReturnType<typeof useQueryClient>) {
  void qc.invalidateQueries({ queryKey: [PLUGIN_QUERY_KEY] });
  // Re-scan the loader so newly enabled plugins contribute routes
  // / menu / widgets immediately.
  void pluginLoader.refresh();
}

export type ReconcileResult = {
  slug: string;
  version: string;
  action: 'kept' | 'installed' | 'updated';
};

/**
 * useReconcilePlugin pins one plugin to an exact catalog version: the host
 * keeps, installs or moves it so the record, files and binary agree, with
 * role grants intact. `enabled` must be sent, because the server defaults an
 * omitted flag to true and would re-enable a plugin the operator turned off.
 */
export function useReconcilePlugin() {
  const { t } = useTranslation('plugins');
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async ({ slug, version, enabled }: { slug: string; version: string; enabled: boolean }) =>
      assertSuccess(
        await api.post<ReconcileResult>(`/appstore/plugins/${encodeURIComponent(slug)}/reconcile`, {
          version,
          enabled,
        }),
      ),
    meta: {
      success: (data: unknown) => {
        const result = data as ReconcileResult;
        const outcome =
          result.action === 'installed'
            ? t('repair.reconciledInstalled')
            : result.action === 'updated'
              ? t('repair.reconciledUpdated')
              : t('repair.reconciledKept');
        return t('repair.reconciled', {
          slug: result.slug,
          version: result.version,
          outcome,
        });
      },
    },
    onSuccess: () => refreshAll(qc),
  });
}

export type PluginChannelResult = { slug: string; prereleases: boolean | null };

/**
 * useSetPluginChannel saves one plugin's prerelease override; null clears it.
 * The catalog is refreshed because the host filters its offer by the setting.
 */
export function useSetPluginChannel() {
  const { t } = useTranslation('plugins');
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async ({ slug, prereleases }: { slug: string; prereleases: boolean | null }) =>
      assertSuccess(
        await api.put<PluginChannelResult>(`/appstore/plugins/${encodeURIComponent(slug)}/channel`, { prereleases }),
      ),
    meta: { success: t('channels.saved'), error: t('channels.saveFailed') },
    onSuccess: () => void qc.invalidateQueries({ queryKey: [PLUGIN_QUERY_KEY] }),
  });
}

export function useUninstallPlugin() {
  const { t } = useTranslation('plugins');
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ slug, purgeData }: { slug: string; purgeData: boolean }) =>
      api
        .post<{ roles_stripped?: string[] }>('/appstore/plugins/uninstall', {
          slug,
          purge_data: purgeData,
        })
        .then((r) => {
          // The api client resolves on every non-401 status, so a
          // failed response would otherwise land in onSuccess and
          // toast "uninstalled" over a plugin that is still there.
          if (!r.success) throw new Error(r.error ?? t('toast.uninstall_failed'));
          return r.data?.roles_stripped ?? [];
        }),
    meta: {
      // Uninstall strips the plugin's keys from any role that still
      // granted them. Say which, so an admin who kept a custom role
      // pointed at the plugin learns it changed from the toast rather
      // than from a user who lost access.
      success: (roles: string[]) =>
        roles.length > 0 ? t('toast.uninstalled_roles_stripped', { roles: roles.join(', ') }) : t('toast.uninstalled'),
    },
    onSuccess: () => {
      refreshAll(qc);
      void qc.invalidateQueries({ queryKey: ['roles'] });
    },
  });
}
