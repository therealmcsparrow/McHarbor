// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useQuery } from '@tanstack/react-query';
import { api } from '@core/api/client';
import type { ContainerInfo } from '@core/types/dockerContainers';
import { useStacksForEnvironment } from '@resources/hooks/useStacksForEnvironment';
import { assertSuccess } from '@resources/utils/api-mutation';
import { containerRef, type ServiceChoice } from './statusItemDraft';
import { useStatusSourceSubjects } from './useStatusPages';

/** The container names of an environment, listed only while the row's kind is container. */
function useContainerChoices(envId: string, enabled: boolean) {
  return useQuery({
    queryKey: ['status-pages', 'container-choices', envId],
    queryFn: () => api.get<ContainerInfo[]>('/containers', { all: 'true', env: envId }).then(assertSuccess),
    enabled: enabled && envId !== '',
    select: (containers): ServiceChoice[] =>
      containers
        .map((c) => containerRef(c.Names))
        .filter((ref) => ref !== '')
        .sort((a, b) => a.localeCompare(b))
        .map((ref) => ({ value: ref, label: ref })),
  });
}

/**
 * What the service dropdown offers for an environment and kind: stacks and containers come
 * from the host's own lists, a plugin kind from the services its plugin reports. Only the
 * list that matches the kind is fetched.
 */
export function useStatusServiceChoices(envId: string, kind: string) {
  const stacks = useStacksForEnvironment(envId, kind === 'stack');
  const containers = useContainerChoices(envId, kind === 'container');
  const plugin = useStatusSourceSubjects(envId, kind, kind !== 'stack' && kind !== 'container');
  if (kind === 'stack') {
    const choices = (stacks.data ?? []).map((s) => ({ value: s.name, label: s.name }));
    return { choices, loading: stacks.isLoading };
  }
  if (kind === 'container') return { choices: containers.data ?? [], loading: containers.isLoading };
  const choices = (plugin.data ?? []).map((s) => ({ value: s.id, label: s.name }));
  return { choices, loading: plugin.isLoading };
}
