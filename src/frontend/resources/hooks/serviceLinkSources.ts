// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMemo } from 'react';
import { useQueries } from '@tanstack/react-query';
import { api } from '@core/api/client';
import { apiClientPath, usePluginCapabilities } from '@core/plugins/capabilities';
import { assertSuccess } from '@resources/utils/api-mutation';
import { safeServiceUrl, type ServiceLink } from '@resources/utils/service-links';

const REFRESH_MS = 30_000;
const MAX_ROWS = 200;
const MAX_NAME_LENGTH = 64;

/** Where a sourced link came from: the plugin and the group label it declared. */
export type ServiceLinkSourceRef = { plugin: string; labelKey: string; labelNs: string };

/** One row of a `service-link-source` route, after the host has vetted its URL. */
export type SourcedLink = ServiceLink &
  ServiceLinkSourceRef & {
    containerId?: string;
    environmentId?: string;
  };

function text(value: unknown): string | undefined {
  return typeof value === 'string' && value.trim() !== '' ? value.trim() : undefined;
}

/**
 * Turns a route's JSON into links; a row that names no environment belongs to the one requested. A row whose URL is not a plain http(s) link is dropped,
 * so a plugin cannot put a `javascript:` URL into a launcher the host renders as an anchor.
 */
export function parseSourceRows(
  raw: unknown,
  source: ServiceLinkSourceRef,
  host?: string,
  requestedEnv?: string,
): SourcedLink[] {
  if (!Array.isArray(raw)) return [];
  const out: SourcedLink[] = [];
  for (const row of raw.slice(0, MAX_ROWS)) {
    if (typeof row !== 'object' || row === null) continue;
    const r = row as Record<string, unknown>;
    const url = typeof r.url === 'string' ? safeServiceUrl(r.url, { host }) : null;
    if (!url) continue;
    const label = (text(r.name) ?? new URL(url).hostname).slice(0, MAX_NAME_LENGTH);
    out.push({
      name: label,
      url,
      ...source,
      containerId: text(r.containerId),
      environmentId: text(r.environmentId) ?? requestedEnv,
    });
  }
  return out;
}

const keepData = (results: { data?: unknown }[]) => results.map((r) => r.data);

/**
 * Links that active `service-link-source` plugins report, from the routes they declare.
 * The route is called once per environment in `envIds`. A route that fails (no view key, plugin down) is left out without a toast, because the
 * launcher still works from container labels.
 */
export function useServiceLinkSources(
  hostFor: (envId: string | null) => string | undefined,
  envIds: (string | null)[],
  enabled = true,
): SourcedLink[] {
  const scopes = useMemo(() => [...new Set(envIds.filter((id): id is string => !!id))], [envIds]);
  const declared = usePluginCapabilities('service-link-source');
  const sources = useMemo(() => declared.filter((c) => c.path && c.labelKey && c.labelNs), [declared]);
  const requests = useMemo(
    () => sources.flatMap((source) => scopes.map((envId) => ({ source, envId }))),
    [sources, scopes],
  );
  const datas = useQueries({
    queries: requests.map(({ source, envId }) => ({
      queryKey: ['service-link-source', source.plugin, source.path, envId],
      queryFn: () => api.get<unknown>(apiClientPath(source.path ?? ''), { env: envId }).then(assertSuccess),
      enabled,
      retry: false,
      staleTime: REFRESH_MS,
      refetchInterval: REFRESH_MS,
    })),
    combine: keepData,
  });
  return useMemo(
    () =>
      requests.flatMap(({ source, envId }, i) =>
        parseSourceRows(
          datas[i],
          { plugin: source.plugin, labelKey: source.labelKey ?? '', labelNs: source.labelNs ?? '' },
          hostFor(envId),
          envId,
        ),
      ),
    [datas, hostFor, requests],
  );
}
