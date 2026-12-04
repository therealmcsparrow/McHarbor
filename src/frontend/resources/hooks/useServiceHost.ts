// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useCallback, useMemo } from 'react';
import { useEnvironmentStore } from '@resources/stores/environment';
import { resolveServiceHost } from '@resources/utils/service-links';
import { useEnvironmentList } from './useEnvironmentList';

/** The host McHarbor is opened on, the fallback when an environment sets no public host. */
export function browserServiceHost(): string | undefined {
  return typeof window === 'undefined' ? undefined : window.location.hostname || undefined;
}

/** Returns what `{{host}}` means for links on a given environment: its public host, else the browser's host. */
export function useServiceHostResolver(): (envId: string | null | undefined) => string | undefined {
  const { data } = useEnvironmentList();
  const publicHosts = useMemo(() => {
    const map = new Map<string, string>();
    for (const item of data ?? []) if (item.publicHost) map.set(item.id, item.publicHost);
    return map;
  }, [data]);
  return useCallback(
    (envId) => resolveServiceHost(envId ? publicHosts.get(envId) : undefined, browserServiceHost()),
    [publicHosts],
  );
}

/** The `{{host}}` value for the environment selected in the header. */
export function useCurrentServiceHost(): string | undefined {
  const resolve = useServiceHostResolver();
  const currentId = useEnvironmentStore((s) => s.currentId);
  return resolve(currentId);
}
